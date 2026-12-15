package api

// Telegram etkileşimli onay (ÜRÜN-24).
//
// "Düğmeler" açık Telegram kanalının sorun bildirimlerinde Onayla / 1 sa
// ertele satır içi düğmeleri bulunur (notify/kanal/providers.go). Panel bu
// botların güncellemelerini getUpdates uzun yoklamasıyla alır: genel adres ya
// da webhook gerekmez. Botta webhook kuruluysa ya da aynı bot başka bir
// yerde yoklanıyorsa Telegram 409 döner; yoklayıcı bekleyip yeniden dener.
//
// Düğmeye basan Telegram hesabı Hesap sayfasında üretilen bağlama koduyla
// bir panel kullanıcısına bağlanır (botta "/start <kod>"). Eşlemesi olmayan,
// devre dışı, editörden düşük ya da olayı göremeyen kullanıcının tıklaması
// reddedilir; işlem kaydına "Telegram" kaynağıyla yazılır.
//
//	GET    /api/auth/telegram        bağlı hesap
//	POST   /api/auth/telegram/code   bağlama kodu (10 dk)
//	DELETE /api/auth/telegram        bağlantıyı kaldır

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/base32"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/notify/kanal"
	"github.com/kadirsungurlu/bekci/internal/store"
)

const (
	tgCodeTTL      = 10 * time.Minute
	tgSnoozeMin    = 60
	tgPollTimeout  = 25 // sn, getUpdates uzun yoklama
	tgRescanPeriod = 30 * time.Second
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/auth/telegram", s.auth(s.telegramLinkGet))
		mux.Handle("POST /api/auth/telegram/code", s.auth(s.telegramLinkCode))
		mux.Handle("DELETE /api/auth/telegram", s.auth(s.telegramLinkDelete))
	})
	backgroundTasks = append(backgroundTasks, func(s *Server, ctx context.Context, _ string) { s.telegramBots(ctx) })
}

// tgState bağlama kodları (bellekte; yeniden başlatmada kaybolur).
type tgState struct {
	mu    sync.Mutex
	codes map[string]tgCode
}

type tgCode struct {
	userID int64
	until  time.Time
}

func (s *Server) tg() *tgState {
	return extState(s, "telegram", func() *tgState { return &tgState{codes: map[string]tgCode{}} })
}

func (s *Server) telegramLinkGet(w http.ResponseWriter, r *http.Request) {
	l, ok, err := s.store.TelegramLinkOf(r.Context(), userFrom(r).ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	out := map[string]any{"linked": ok}
	if ok {
		out["link"] = l
	}
	writeJSON(w, http.StatusOK, out)
}

func (s *Server) telegramLinkCode(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if u.APIKeyName != "" {
		writeError(w, http.StatusForbidden, "Telegram bağlama kodu yalnız oturumla alınır")
		return
	}
	b := make([]byte, 5)
	rand.Read(b)
	code := base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(b) // 8 karakter
	until := s.now().Add(tgCodeTTL)
	st := s.tg()
	st.mu.Lock()
	for c, v := range st.codes {
		if v.userID == u.ID || s.now().After(v.until) {
			delete(st.codes, c)
		}
	}
	st.codes[code] = tgCode{userID: u.ID, until: until}
	st.mu.Unlock()
	writeJSON(w, http.StatusOK, map[string]any{"code": code, "expires_at": until.Unix()})
}

func (s *Server) telegramLinkDelete(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if err := s.store.DeleteTelegramLink(r.Context(), u.ID); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "user.telegram_unlink", "user", u.ID, u.Username, "")
	writeJSON(w, http.StatusOK, map[string]bool{"linked": false})
}

// telegramBots düğmeli Telegram kanallarının botlarını yoklar; kanal
// listesi tgRescanPeriod'da bir yeniden okunur (bot başına tek yoklayıcı).
func (s *Server) telegramBots(ctx context.Context) {
	running := map[string]context.CancelFunc{}
	defer func() {
		for _, c := range running {
			c()
		}
	}()
	for {
		want := map[string]bool{}
		if list, err := s.store.ListNotifications(ctx); err == nil {
			for _, n := range list {
				if n.Type != "telegram" || !n.Active {
					continue
				}
				if tok, on := kanal.TelegramInteractive(n.Config); on {
					want[tok] = true
				}
			}
		}
		for tok, c := range running {
			if !want[tok] {
				c()
				delete(running, tok)
			}
		}
		for tok := range want {
			if running[tok] == nil {
				pctx, cancel := context.WithCancel(ctx)
				running[tok] = cancel
				go s.telegramPoll(pctx, tok)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(tgRescanPeriod):
		}
	}
}

// tgUpdate getUpdates yanıtının kullandığımız alt kümesi.
type tgUpdate struct {
	UpdateID int64 `json:"update_id"`
	Message  *struct {
		Text string `json:"text"`
		From tgUser `json:"from"`
		Chat struct {
			ID   int64  `json:"id"`
			Type string `json:"type"`
		} `json:"chat"`
	} `json:"message"`
	Callback *struct {
		ID   string `json:"id"`
		Data string `json:"data"`
		From tgUser `json:"from"`
	} `json:"callback_query"`
}

type tgUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
	Lang     string `json:"language_code"`
}

var tgClient = &http.Client{Timeout: (tgPollTimeout + 10) * time.Second}

func (s *Server) telegramPoll(ctx context.Context, token string) {
	base := kanal.TelegramAPI() + "/bot" + token
	var offset int64
	warned := false
	for ctx.Err() == nil {
		ups, status, err := tgGetUpdates(ctx, base, offset)
		if err != nil {
			if ctx.Err() != nil {
				return
			}
			if !warned {
				// Belirteç adreste: hatayı adresiyle yazma.
				s.log.Warn("telegram güncellemeleri alınamadı", "durum", status)
				warned = true
			}
			wait := 10 * time.Second
			if status == http.StatusConflict || status == http.StatusUnauthorized {
				wait = time.Minute
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
			continue
		}
		warned = false
		for _, u := range ups {
			if u.UpdateID >= offset {
				offset = u.UpdateID + 1
			}
			s.telegramUpdate(ctx, base, u)
		}
	}
}

func tgGetUpdates(ctx context.Context, base string, offset int64) ([]tgUpdate, int, error) {
	u := fmt.Sprintf("%s/getUpdates?timeout=%d&offset=%d&allowed_updates=%%5B%%22message%%22%%2C%%22callback_query%%22%%5D", base, tgPollTimeout, offset)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, 0, err
	}
	resp, err := tgClient.Do(req)
	if err != nil {
		return nil, 0, errors.New("bağlantı hatası")
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, resp.StatusCode, fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	var out struct {
		OK     bool       `json:"ok"`
		Result []tgUpdate `json:"result"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&out); err != nil || !out.OK {
		return nil, resp.StatusCode, errors.New("geçersiz yanıt")
	}
	return out.Result, resp.StatusCode, nil
}

func tgCall(ctx context.Context, base, method string, payload map[string]any) {
	b, _ := json.Marshal(payload)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, base+"/"+method, bytes.NewReader(b))
	if err != nil {
		return
	}
	req.Header.Set("Content-Type", "application/json")
	if resp, err := tgClient.Do(req); err == nil {
		resp.Body.Close()
	}
}

func tgText(lang, tr, en string) string {
	if strings.HasPrefix(lang, "en") {
		return en
	}
	return tr
}

// telegramUpdate tek güncellemeyi işler: "/start <kod>" bağlama, düğme
// tıklaması onay/erteleme.
func (s *Server) telegramUpdate(ctx context.Context, base string, u tgUpdate) {
	switch {
	case u.Message != nil:
		m := u.Message
		f := strings.Fields(m.Text)
		if len(f) != 2 || (f[0] != "/start" && f[0] != "/baglan" && f[0] != "/link") || m.Chat.Type != "private" {
			return
		}
		reply := s.telegramLink(ctx, strings.ToUpper(f[1]), m.From)
		tgCall(ctx, base, "sendMessage", map[string]any{"chat_id": m.Chat.ID, "text": tgText(m.From.Lang, reply[0], reply[1])})
	case u.Callback != nil:
		c := u.Callback
		tr, en := s.telegramAction(ctx, c.Data, c.From)
		tgCall(ctx, base, "answerCallbackQuery", map[string]any{"callback_query_id": c.ID, "text": tgText(c.From.Lang, tr, en), "show_alert": true})
	}
}

func (s *Server) telegramLink(ctx context.Context, code string, from tgUser) [2]string {
	st := s.tg()
	st.mu.Lock()
	v, ok := st.codes[code]
	if ok {
		delete(st.codes, code)
	}
	st.mu.Unlock()
	if !ok || s.now().After(v.until) || from.ID == 0 {
		return [2]string{"Kod geçersiz ya da süresi dolmuş. Panelde Hesap sayfasından yeni kod alın.",
			"The code is invalid or expired. Get a new code from the Account page."}
	}
	usr, err := s.store.UserByID(ctx, v.userID)
	if err != nil || usr.Disabled {
		return [2]string{"Kullanıcı bulunamadı.", "User not found."}
	}
	if err := s.store.SetTelegramLink(ctx, usr.ID, from.ID, from.Username, s.now().Unix()); err != nil {
		return [2]string{"Bağlanamadı, yeniden deneyin.", "Could not link, please try again."}
	}
	s.store.AddAudit(ctx, store.AuditEntry{UserID: usr.ID, Username: usr.Username, Action: "user.telegram_link",
		TargetType: "user", TargetID: usr.ID, TargetName: usr.Username, Detail: tgWho(from), IP: "telegram"})
	return [2]string{"Telegram hesabınız " + usr.Username + " kullanıcısına bağlandı.",
		"Your Telegram account is linked to " + usr.Username + "."}
}

func tgWho(f tgUser) string {
	if f.Username != "" {
		return "Telegram: @" + f.Username
	}
	return "Telegram: " + strconv.FormatInt(f.ID, 10)
}

// telegramAction düğme tıklamasını uygular; yanıt metni (tr, en).
func (s *Server) telegramAction(ctx context.Context, data string, from tgUser) (string, string) {
	snooze := strings.HasPrefix(data, kanal.TelegramSnoozePrefix)
	rest, ok := strings.CutPrefix(data, kanal.TelegramAckPrefix)
	if snooze {
		rest, ok = strings.CutPrefix(data, kanal.TelegramSnoozePrefix)
	}
	id, err := strconv.ParseInt(rest, 10, 64)
	if !ok || err != nil || id <= 0 {
		return "Geçersiz düğme.", "Invalid button."
	}
	uid, err := s.store.TelegramUser(ctx, from.ID)
	if err != nil {
		return "Şu an işlenemedi, yeniden deneyin.", "Could not process, try again."
	}
	if uid == 0 {
		return "Telegram hesabınız panelde bir kullanıcıya bağlı değil (Hesap > Telegram).",
			"Your Telegram account is not linked to a panel user (Account > Telegram)."
	}
	usr, err := s.store.UserByID(ctx, uid)
	if err != nil || usr.Disabled || store.RoleRank(usr.Role) < store.RoleRank(store.RoleEditor) {
		return "Bu işlem için yetkiniz yok.", "You are not allowed to do this."
	}
	inc, err := s.store.GetIncident(ctx, id)
	if err != nil || !s.canSeeIncident(ctx, usr, inc) {
		return "Olay bulunamadı.", "Incident not found."
	}
	if inc.ResolvedAt != 0 {
		return "Olay zaten kapanmış.", "The incident is already resolved."
	}
	now := s.now()
	detail := tgWho(from)
	if snooze {
		err = s.store.SnoozeIncident(ctx, inc.ID, now.Add(tgSnoozeMin*time.Minute).Unix(), usr.Username, now.Unix())
	} else {
		err = s.store.AckIncident(ctx, inc.ID, usr.Username, "", now.Unix())
	}
	if errors.Is(err, store.ErrIncidentClosed) {
		return "Olay zaten kapanmış.", "The incident is already resolved."
	}
	if err != nil {
		return "Şu an işlenemedi, yeniden deneyin.", "Could not process, try again."
	}
	action := "incident.ack"
	if snooze {
		action, detail = "incident.snooze", fmt.Sprintf("%d dk; %s", tgSnoozeMin, detail)
	}
	s.store.AddAudit(ctx, store.AuditEntry{UserID: usr.ID, Username: usr.Username, Action: action,
		TargetType: "incident", TargetID: inc.ID, TargetName: incidentLabel(inc), Detail: detail, IP: "telegram"})
	if !snooze {
		s.notifyAcked(ctx, inc, usr.Username, "", now)
	}
	s.liveActivityAsync(inc.ID, false)
	if fresh, err := s.store.GetIncident(ctx, inc.ID); err == nil {
		s.publishIncident(ctx, fresh, nil, false)
	}
	if snooze {
		return "Olay 1 saat ertelendi (" + usr.Username + ").", "Incident snoozed for 1 hour (" + usr.Username + ")."
	}
	return "Olay onaylandı (" + usr.Username + ").", "Incident acknowledged (" + usr.Username + ")."
}
