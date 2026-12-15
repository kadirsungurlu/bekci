package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kişisel iletişim yolları (ÜRÜN-11a, docs/NOBET-TASARIM.md 6): kullanıcı
// kendi adımlarını okur/yazar; yönetici başkasınınkini yalnız okur. Pro
// nöbet kanalı bu adımları kullanır; ücretsiz sürümde yalnız kayıttır.
func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/auth/contacts", s.auth(s.getMyContacts))
		mux.Handle("PUT /api/auth/contacts", s.auth(s.putMyContacts))
		mux.Handle("POST /api/auth/contacts/test", s.auth(s.testMyContacts))
		mux.Handle("GET /api/users/{id}/contacts", s.admin(s.getUserContacts))
	})
}

func (s *Server) getMyContacts(w http.ResponseWriter, r *http.Request) {
	cs, err := s.store.UserContacts(r.Context(), userFrom(r).ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) getUserContacts(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.UserByID(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	cs, err := s.store.UserContacts(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, cs)
}

func (s *Server) putMyContacts(w http.ResponseWriter, r *http.Request) {
	var in []store.UserContact
	if !readJSON(w, r, &in) {
		return
	}
	u := userFrom(r)
	cs, msg, err := s.validateContacts(r, u, in)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if msg != "" {
		writeError(w, http.StatusBadRequest, msg)
		return
	}
	if err := s.store.SetUserContacts(r.Context(), u.ID, cs); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "user.contacts_update", "user", u.ID, u.Username, contactsDetail(cs))
	writeJSON(w, http.StatusOK, cs)
}

// validateContacts adımları denetler ve olağanlaştırır (boşluk, küçük harf).
// Kurallar: en çok 5 adım, gecikme 0-60 dk ve sırayla azalmaz, aynı yöntem
// iki kez yok, e-posta adımı için hesapta adres, kanal adımı var olan kanal.
func (s *Server) validateContacts(r *http.Request, u store.User, in []store.UserContact) ([]store.UserContact, string, error) {
	if len(in) > store.MaxContactSteps {
		return nil, fmt.Sprintf("En çok %d adım", store.MaxContactSteps), nil
	}
	out := make([]store.UserContact, 0, len(in))
	seen := map[string]bool{}
	prev := 0
	for i, c := range in {
		c.Method = strings.ToLower(strings.TrimSpace(c.Method))
		switch {
		case c.Method == store.ContactIOS, c.Method == store.ContactWebPush:
		case c.Method == store.ContactEmail:
			if u.Email == "" {
				return nil, "E-posta adımı için hesabınızda e-posta adresi yok", nil
			}
		case c.ChannelID() > 0:
			id := c.ChannelID()
			c.Method = fmt.Sprintf("%s:%d", store.ContactChannel, id) // "channel:007" -> "channel:7"
			ok, err := s.store.ExistingNotificationIDs(r.Context(), []int64{id})
			if err != nil {
				return nil, "", err
			}
			if !ok[id] {
				return nil, fmt.Sprintf("%d. adım: kanal bulunamadı", i+1), nil
			}
		default:
			return nil, fmt.Sprintf("%d. adım: bilinmeyen yöntem", i+1), nil
		}
		if c.DelayMin < 0 || c.DelayMin > store.MaxContactDelay {
			return nil, fmt.Sprintf("%d. adım: gecikme 0-%d dk olmalı", i+1, store.MaxContactDelay), nil
		}
		if c.DelayMin < prev {
			return nil, fmt.Sprintf("%d. adım: gecikme önceki adımdan küçük olamaz", i+1), nil
		}
		if seen[c.Method] {
			return nil, fmt.Sprintf("%d. adım: aynı yöntem iki kez", i+1), nil
		}
		seen[c.Method] = true
		prev = c.DelayMin
		out = append(out, c)
	}
	return out, "", nil
}

// contactsDetail işlem kaydı ayrıntısı: "ios+0, email+5".
func contactsDetail(cs []store.UserContact) string {
	parts := make([]string, len(cs))
	for i, c := range cs {
		parts[i] = fmt.Sprintf("%s+%d", c.Method, c.DelayMin)
	}
	return strings.Join(parts, ", ")
}

// contactTestResult "kendime deneme" sonucunda bir adım.
type contactTestResult struct {
	Method string `json:"method"`
	OK     bool   `json:"ok"`
	Error  string `json:"error,omitempty"`
}

// testMyContacts kayıtlı adımların her birine gecikmesiz deneme bildirimi
// gönderir (sırayla, adım başına 20 sn) ve adım başına sonucu döner. Kanal
// kurallarından (süzgeç, sessiz saat) geçmez. Dakikada test sınırı ortaktır.
func (s *Server) testMyContacts(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if !s.notifyRL.allowTest(u.ID, s.now()) {
		w.Header().Set("Retry-After", "60")
		writeError(w, http.StatusTooManyRequests, "Çok fazla test isteği; bir dakika sonra tekrar deneyin")
		return
	}
	cs, err := s.store.UserContacts(r.Context(), u.ID)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if len(cs) == 0 {
		writeError(w, http.StatusBadRequest, "Kayıtlı bildirim yolu yok")
		return
	}
	lang := userLang(r)
	out := make([]contactTestResult, 0, len(cs))
	for _, c := range cs {
		ctx, cancel := context.WithTimeout(r.Context(), pushSendTimeout)
		err := s.sendContactTest(ctx, u, c, lang)
		cancel()
		res := contactTestResult{Method: c.Method, OK: err == nil}
		if err != nil {
			res.Error = err.Error()
		}
		out = append(out, res)
	}
	s.audit(r, store.User{}, "user.contacts_test", "user", u.ID, u.Username, contactsDetail(cs))
	writeJSON(w, http.StatusOK, out)
}

// sendContactTest tek adıma deneme bildirimi.
func (s *Server) sendContactTest(ctx context.Context, u store.User, c store.UserContact, lang string) error {
	return s.SendContact(ctx, u, c, notify.Event{Kind: notify.KindTest, MonitorName: "Test", Time: s.now(), Lang: lang})
}

// SendContact kullanıcının tek iletişim adımına olayı gönderir (kural hattı
// yok; Pro nöbet kanalı da bunu kullanır). Deneme olayında e-posta sabit
// deneme metnidir, diğerlerinde e-posta kanalının olay metni.
func (s *Server) SendContact(ctx context.Context, u store.User, c store.UserContact, ev notify.Event) error {
	lang := ev.Lang
	switch {
	case c.Method == store.ContactIOS:
		return (&iosSender{s}).SendIOS(ctx, []string{u.Username}, ev)
	case c.Method == store.ContactWebPush:
		subs, err := s.store.PushSubscriptionsForUser(ctx, u.ID)
		if err != nil {
			return fmt.Errorf("veritabanı hatası")
		}
		if len(subs) == 0 {
			return fmt.Errorf("Bu hesapta kayıtlı tarayıcı yok")
		}
		if sent, failed := s.pushTo(ctx, subs, ev); sent == 0 {
			return fmt.Errorf("%d cihazın hiçbirine ulaşılamadı", failed)
		}
		return nil
	case c.Method == store.ContactEmail:
		if u.Email == "" {
			return fmt.Errorf("Hesapta e-posta adresi yok")
		}
		ch, ok := s.systemMailer(ctx)
		if !ok {
			return fmt.Errorf("Sistem e-postası ayarlı değil (Ayarlar > Genel)")
		}
		if ev.Kind != notify.KindTest {
			cfg, err := mailTo(ch.Config, u.Email)
			if err == nil {
				err = s.notifier.SendDirect("email", cfg, ev)
			}
			if err != nil {
				return fmt.Errorf("%s", notify.SanitizeSendError("email", ch.Config, err))
			}
			return nil
		}
		subject, text := contactTestMail(lang)
		if err := s.mailer(ctx, ch.Config, u.Email, subject, text, ""); err != nil {
			return fmt.Errorf("%s", notify.SanitizeSendError("email", ch.Config, err))
		}
		return nil
	case c.ChannelID() > 0:
		ch, err := s.store.GetNotification(ctx, c.ChannelID())
		if err != nil {
			return fmt.Errorf("Kanal bulunamadı")
		}
		if !ch.Active {
			return fmt.Errorf("Kanal kapalı")
		}
		if ev.Kind != notify.KindTest && ch.Lang != "" {
			ev.Lang = ch.Lang
		}
		done := make(chan error, 1)
		go func() {
			if ev.Kind == notify.KindTest {
				done <- s.notifier.TestLang(ch.Type, ch.Config, lang)
				return
			}
			done <- s.notifier.SendDirect(ch.Type, ch.Config, ev)
		}()
		select {
		case err := <-done:
			if err != nil {
				return fmt.Errorf("%s", notify.SanitizeSendError(ch.Type, ch.Config, err))
			}
			return nil
		case <-ctx.Done():
			return fmt.Errorf("zaman aşımı")
		}
	}
	return fmt.Errorf("bilinmeyen yöntem")
}

// contactTestMail "kendime deneme" e-postasının konusu ve metni.
func contactTestMail(lang string) (subject, text string) {
	if lang == "en" {
		return "Bekci: test notification", "This is a test of your personal notification route. If you received it, the e-mail step works."
	}
	return "Bekci: deneme bildirimi", "Bu, kişisel bildirim yolunuzun denemesidir. Bu e-postayı aldıysanız e-posta adımı çalışıyor."
}

// mailTo sistem e-posta kanalı ayarında alıcıyı değiştirir.
func mailTo(cfg json.RawMessage, to string) (json.RawMessage, error) {
	var m map[string]any
	if err := json.Unmarshal(cfg, &m); err != nil {
		return nil, err
	}
	m["to"] = to
	return json.Marshal(m)
}
