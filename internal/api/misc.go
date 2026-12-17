package api

import (
	"context"
	"encoding/csv"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// summary liste ekranının sağındaki "Mevcut durum" ve "Son 24 saat" kutuları.
func (s *Server) summary(w http.ResponseWriter, r *http.Request) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	now := s.now()
	hourly, err := s.store.HourlyAll(r.Context(), now.Unix()-now.Unix()%3600-23*3600)
	if err != nil {
		s.dbError(w, err)
		return
	}
	out, err := s.summaryOf(r, monitors, hourly, now)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, out)
}

// summaryOf özet kutularının verisi; mobil ana ekran aynı monitör listesi ve
// saatlik özetle çağırır (ikinci kez okunmaz).
func (s *Server) summaryOf(r *http.Request, monitors []store.Monitor, hourly map[int64][]store.Bucket, now time.Time) (map[string]any, error) {
	var err error
	vis := visibleTo(userFrom(r))
	var up, down, pending, paused, maint, total int
	var sumUp, sumDown int64
	for _, m := range monitors {
		if !vis.can(m.ID) {
			continue
		}
		total++
		if !m.Active {
			paused++
			continue
		}
		switch {
		case m.Status == store.StatusMaintenance || s.engine.InMaintenance(m.ID, now):
			maint++
		case m.Status == store.StatusUp:
			up++
		case m.Status == store.StatusDown:
			down++
		default:
			pending++
		}
		for _, b := range hourly[m.ID] {
			sumUp += b.Up
			sumDown += b.Down
		}
	}
	since := now.Add(-24 * time.Hour).Unix()
	var incidents int
	if vis.all {
		incidents, err = s.store.CountIncidentsSince(r.Context(), since)
	} else {
		var list []store.Incident
		list, err = s.store.IncidentsFor(r.Context(), vis.list(), since, 10000)
		for _, in := range list {
			if in.StartedAt >= since {
				incidents++
			}
		}
	}
	if err != nil {
		return nil, err
	}
	var uptime *float64
	if sumUp+sumDown > 0 {
		pct := 100 * float64(sumUp) / float64(sumUp+sumDown)
		uptime = &pct
	}
	return map[string]any{
		"total": total, "up": up, "down": down, "pending": pending, "paused": paused, "maintenance": maint,
		"uptime_24h": uptime, "incidents_24h": incidents,
	}, nil
}

// incidentFilterOf olay listesi/istatistiği ortak süzgeci (sorgu + görünürlük).
// paged: offset verildi; hata dönerse ileti 400 ile yazılır.
func incidentFilterOf(r *http.Request) (f store.IncidentFilter, paged bool, bad string) {
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	kind := q.Get("kind")
	if !store.ValidKindGroup(kind) {
		return f, paged, "Geçersiz olay türü"
	}
	f = store.IncidentFilter{Before: before, Limit: limit, Kind: kind, Open: q.Get("open") == "1", Query: q.Get("q"), Fold: q.Get("fold") == "1"}
	// Sayfa numaralı liste: offset + toplam (X-Total-Count). Sayfa boyu 1-100.
	paged = q.Has("offset")
	if paged {
		f.Before = 0
		f.Offset, _ = strconv.Atoi(q.Get("offset"))
		if f.Offset < 0 || f.Offset > store.MaxIncidentOffset {
			return f, paged, "Geçersiz sayfa"
		}
		if f.Limit <= 0 {
			f.Limit = 25
		}
		f.Limit = min(f.Limit, 100)
	}
	// Süzgeçler: monitör / sunucu, başlangıç tarihi aralığı (unix), metin.
	f.MonitorID, _ = strconv.ParseInt(q.Get("monitor_id"), 10, 64)
	f.ServerID, _ = strconv.ParseInt(q.Get("server_id"), 10, 64)
	f.From, _ = strconv.ParseInt(q.Get("from"), 10, 64)
	f.To, _ = strconv.ParseInt(q.Get("to"), 10, 64)
	if len(f.Query) > 200 {
		f.Query = f.Query[:200]
	}
	f.NoMesh = userFrom(r).Role != store.RoleAdmin
	if vis := visibleTo(userFrom(r)); !vis.all {
		// Müşteri kısıtlı izleyici: izinli monitörlerin ve atanmış sunucuların olayları.
		f.MonitorIDs, f.ServerIDs = vis.list(), vis.serverList()
		f.ManualScoped = userFrom(r).Scoped
	}
	return f, paged, ""
}

func (s *Server) listIncidents(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	f, paged, bad := incidentFilterOf(r)
	if bad != "" {
		writeError(w, http.StatusBadRequest, bad)
		return
	}
	asCSV := q.Get("format") == "csv"
	var list []store.Incident
	var err error
	if asCSV {
		list, err = s.allIncidents(r.Context(), f)
	} else {
		list, err = s.store.ListIncidents(r.Context(), f)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	if u := userFrom(r); !canSeeConfig(u) {
		groups, err := s.groupIDs(r)
		if err != nil {
			s.dbError(w, err)
			return
		}
		for k := range list {
			if store.IsServerIncident(list[k].Kind) {
				continue // neden sunucu metriğinden üretilir, temizlenecek bir şey yok
			}
			typ := ""
			if groups[list[k].MonitorID] {
				typ = "group"
			}
			list[k].Cause = viewerMessage(u, typ, store.StatusDown, list[k].Cause)
		}
	}
	if paged && !asCSV {
		total, err := s.store.CountIncidents(r.Context(), f)
		if err != nil {
			s.dbError(w, err)
			return
		}
		w.Header().Set("X-Total-Count", strconv.Itoa(total))
	}
	lang := responseLang(w)
	localizeIncidents(lang, list)
	if asCSV {
		s.writeIncidentsCSV(w, lang, list)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

// csvExportMax CSV dışa aktarımındaki en fazla satır (süzgeçle daraltılır).
const csvExportMax = 10000

// allIncidents süzgece uyan olayları sayfalayarak toplar (en fazla csvExportMax).
func (s *Server) allIncidents(ctx context.Context, f store.IncidentFilter) ([]store.Incident, error) {
	var out []store.Incident
	f.Limit, f.Offset = 500, 0
	for len(out) < csvExportMax {
		page, err := s.store.ListIncidents(ctx, f)
		if err != nil {
			return nil, err
		}
		out = append(out, page...)
		if len(page) < f.Limit {
			break
		}
		f.Before = page[len(page)-1].ID
	}
	if len(out) > csvExportMax {
		out = out[:csvExportMax]
	}
	return out, nil
}

// writeIncidentsCSV olay listesini CSV olarak yazar (UTF-8 BOM ile: Excel
// Türkçe karakterleri doğru açar). Zamanlar yerel saatte RFC 3339'dur; süre
// saniye cinsindendir (süren olayda şu ana kadar).
func (s *Server) writeIncidentsCSV(w http.ResponseWriter, lang string, list []store.Incident) {
	now := s.now()
	name := "olaylar"
	if lang == i18n.EN {
		name = "incidents"
	}
	h := w.Header()
	h.Set("Content-Type", "text/csv; charset=utf-8")
	h.Set("Content-Disposition", `attachment; filename="`+name+`-`+now.Format("2006-01-02")+`.csv"`)
	h.Set("Cache-Control", "no-store")
	w.Write([]byte("\xEF\xBB\xBF"))
	cw := csv.NewWriter(w)
	cw.Write([]string{"id", "kind", "source", "started_at", "resolved_at", "duration_seconds", "cause"})
	for _, in := range list {
		source := in.MonitorName
		switch {
		case store.IsServerIncident(in.Kind):
			source = in.ServerName
		case in.Kind == store.IncidentManual:
			source = in.Title
		}
		started := time.Unix(in.StartedAt, 0).Local().Format(time.RFC3339)
		resolved, end := "", now.Unix()
		if in.ResolvedAt > 0 {
			resolved, end = time.Unix(in.ResolvedAt, 0).Local().Format(time.RFC3339), in.ResolvedAt
		}
		cw.Write([]string{strconv.FormatInt(in.ID, 10), in.Kind, source, started, resolved,
			strconv.FormatInt(max(0, end-in.StartedAt), 10), in.Cause})
	}
	cw.Flush()
}

// groupIDs grup tipindeki monitörlerin kimlikleri (izleyici mesaj temizliği için).
func (s *Server) groupIDs(r *http.Request) (map[int64]bool, error) {
	monitors, err := s.store.ListMonitors(r.Context())
	if err != nil {
		return nil, err
	}
	out := map[int64]bool{}
	for _, m := range monitors {
		if m.Type == "group" {
			out[m.ID] = true
		}
	}
	return out, nil
}

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	st, err := s.store.LoadSettings(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	// Varsayılan User-Agent yalnızca bilgi (formda örnek olarak gösterilir).
	writeJSON(w, http.StatusOK, struct {
		store.AppSettings
		DefaultUserAgent string `json:"default_user_agent"`
		ClientIP         string `json:"client_ip"`
	}{st, check.DefaultUserAgent(), clientIP(r)})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	// GET yanıtı aynen geri gönderilebilsin: salt okunur alan kabul edilip yok sayılır.
	// Gövde kayıtlı ayarların üzerine çözülür: gönderilmeyen alan değişmez
	// (her ayar sayfası yalnızca kendi alanlarını gönderir; ör. Genel sayfası
	// sistem e-postasını ya da ajan güncelleme ayarını sıfırlamasın).
	old, err := s.store.LoadSettings(r.Context())
	if err != nil {
		s.dbError(w, err)
		return
	}
	var body struct {
		store.AppSettings
		DefaultUserAgent string `json:"default_user_agent"`
		ClientIP         string `json:"client_ip"`
	}
	body.AppSettings = cloneSettings(old)
	if !readJSON(w, r, &body) {
		return
	}
	in := body.AppSettings
	if err := in.Validate(); err != nil {
		if writeTimingError(w, err) {
			return
		}
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	// IP izin listesi (ÜRÜN-62): kaydeden kendini dışarıda bırakamaz.
	if !loginAllowOff() && strings.Join(old.LoginAllowNets, ",") != strings.Join(in.LoginAllowNets, ",") &&
		!ipInLoginNets(clientIP(r), in.LoginAllowNets) {
		writeError(w, http.StatusBadRequest, "Şu anki adresiniz ("+clientIP(r)+") izin listesinde yok; kendinizi kilitlememek için ekleyin")
		return
	}
	if in.SystemMailChannelID != old.SystemMailChannelID && keyNoSystemMail(w, r) {
		return
	}
	if err := s.validateSystemMail(r.Context(), in.SystemMailChannelID); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.SaveSettings(r.Context(), in); err != nil {
		s.dbError(w, err)
		return
	}
	s.engine.SetSettings(in)
	s.audit(r, store.User{}, "settings.update", "settings", 0, "", settingsChanges(old, in))
	writeJSON(w, http.StatusOK, in)
}

// cloneSettings ayarların derin kopyası: gövde üzerine çözülürken eski
// değerin dilimleri ve işaretçileri (değişiklik karşılaştırması için) bozulmasın.
func cloneSettings(a store.AppSettings) store.AppSettings {
	b, _ := json.Marshal(a)
	var c store.AppSettings
	json.Unmarshal(b, &c)
	return c
}

// settingsChanges işlem kaydı için değişen ayarların listesi (Türkçe saklanır).
func settingsChanges(old, in store.AppSettings) string {
	var changed []string
	add := func(cond bool, label string) {
		if cond {
			changed = append(changed, label)
		}
	}
	add(old.RetentionRawDays != in.RetentionRawDays, "ham kayıt saklama")
	add(old.RetentionHourlyDays != in.RetentionHourlyDays, "saatlik özet saklama")
	add(!slices.Equal(old.CertDays, in.CertDays), "SSL eşikleri")
	add(old.BackupKeep != in.BackupKeep, "yedek sayısı")
	add(old.NotifyLang != in.NotifyLang, "bildirim dili")
	add(old.CheckUserAgent != in.CheckUserAgent, "User-Agent")
	add(old.LocalLocationName != in.LocalLocationName, "ana sunucu konum adı")
	add(old.IncidentKeep() != in.IncidentKeep(), "olay saklama")
	add(old.CaptureKeep() != in.CaptureKeep(), "istek/yanıt saklama")
	add(old.AuditKeep() != in.AuditKeep(), "işlem kaydı saklama")
	add(old.SystemMailChannelID != in.SystemMailChannelID, "sistem e-postası")
	add(old.AgentAutoUpdateOn() != in.AgentAutoUpdateOn(), "ajan otomatik güncelleme")
	add(old.UpdateCheckOn() != in.UpdateCheckOn(), "sürüm denetimi")
	add(old.Require2FA != in.Require2FA, "2FA zorunluluğu: "+map[string]string{"": "kapalı", store.Require2FAAdmins: "yöneticiler", store.Require2FAAll: "herkes"}[in.Require2FA])
	add(strings.Join(old.LoginAllowNets, ",") != strings.Join(in.LoginAllowNets, ","), "Giriş IP izin listesi: "+map[bool]string{true: "kapalı", false: strings.Join(in.LoginAllowNets, ", ")}[len(in.LoginAllowNets) == 0])
	add(old.SessionIdleMin != in.SessionIdleMin, "Oturum boşta zaman aşımı: "+map[bool]string{true: "kapalı", false: strconv.Itoa(in.SessionIdleMin) + " dk"}[in.SessionIdleMin == 0])
	om, nm := old.MeshTiming(), in.MeshTiming()
	add(om.MeshEnabled != nm.MeshEnabled, map[bool]string{true: "mesh açıldı", false: "mesh kapatıldı"}[nm.MeshEnabled])
	add(om.PingSec != nm.PingSec, "mesh ping aralığı")
	add(om.LossThreshold != nm.LossThreshold, "kopukluk eşiği")
	add(om.PanelSec != nm.PanelSec, "panel haberleşme aralığı")
	if len(changed) == 0 {
		return "değişiklik yok"
	}
	return "değişen: " + strings.Join(changed, ", ")
}

// push: /api/push/{token}?status=up|down&msg=...&ping=123
// Cron işleri ve betikler tarafından çağrılır; oturum gerektirmez.
func (s *Server) push(w http.ResponseWriter, r *http.Request) {
	// IP başına cömert bir sınır: token 192 bit, tahmin edilemez; sınır
	// yalnızca kaynak tüketimine (veritabanı sorgusu) karşıdır. Aynı
	// sunucudaki onlarca cron işi rahatça sığar.
	if !s.pushRateOK(w, r) {
		return
	}
	s.pushSignal(w, r, r.PathValue("token"), r.PathValue("op"))
}

// pushRateOK push uçlarının IP başına sınırı; aşılırsa 429 yazar.
func (s *Server) pushRateOK(w http.ResponseWriter, r *http.Request) bool {
	if ok, retry := s.pushRL.allow(clientIP(r), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(retry))
		writeJSON(w, http.StatusTooManyRequests, map[string]any{"ok": false, "error": "çok fazla istek; biraz sonra tekrar deneyin"})
		return false
	}
	return true
}

// pushSignal belirteci belli push sinyalini işler (op: "", start, fail, 0-255).
func (s *Server) pushSignal(w http.ResponseWriter, r *http.Request, token, op string) {
	q := r.URL.Query()
	up := q.Get("status") != "down"
	msg := strings.ToValidUTF8(q.Get("msg"), "�")
	if r := []rune(msg); len(r) > 250 {
		msg = string(r[:250]) // bayta göre kesmek çok baytlı harfleri bozardı
	}
	ping := int64(-1)
	if p, err := strconv.ParseInt(q.Get("ping"), 10, 64); err == nil && p >= 0 {
		ping = p
	}
	// Healthchecks.io uyumlu yollar: /start (iş başladı), /fail (hata),
	// /{0-255} (çıkış kodu). ?exit=N aynı anlamda.
	exit := q.Get("exit")
	var err error
	switch {
	case op == "start":
		err = s.engine.PushStart(r.Context(), token)
		s.pushReply(w, err)
		return
	case op == "fail":
		up = false
	case op != "":
		exit = op
	}
	if exit != "" {
		code, perr := strconv.Atoi(exit)
		if perr != nil || code < 0 || code > 255 {
			writeJSON(w, http.StatusBadRequest, map[string]any{"ok": false, "error": "çıkış kodu 0-255 olmalı"})
			return
		}
		up = code == 0
		if code != 0 {
			if msg == "" {
				msg = fmt.Sprintf("Çıkış kodu %d", code)
			} else {
				msg = fmt.Sprintf("%s (çıkış kodu %d)", msg, code)
			}
		}
	}
	err = s.engine.PushOutput(r.Context(), token, up, msg, ping, readPushBody(r))
	s.pushReply(w, err)
}

// readPushBody POST gövdesinin ilk store.PushOutputMax baytı (ÜRÜN-57): cron
// çıktısı gibi metin. Geçersiz UTF-8 ve denetim karakterleri temizlenir
// (satır sonu ve sekme kalır); boş gövdede nil.
func readPushBody(r *http.Request) *store.PushOutput {
	if r.Method != http.MethodPost || r.Body == nil {
		return nil
	}
	b, _ := io.ReadAll(io.LimitReader(r.Body, store.PushOutputMax+1))
	size := int64(len(b))
	if size == 0 {
		return nil
	}
	trunc := size > store.PushOutputMax
	if trunc {
		b = b[:store.PushOutputMax]
	}
	body := strings.Map(func(c rune) rune {
		if c == '\n' || c == '\t' {
			return c
		}
		if c == '\r' || c < 0x20 || c == 0x7f {
			return -1
		}
		return c
	}, strings.ToValidUTF8(string(b), "\uFFFD"))
	if strings.TrimSpace(body) == "" {
		return nil
	}
	if r.ContentLength > size {
		size = r.ContentLength
	}
	return &store.PushOutput{Body: body, Size: size, Truncated: trunc}
}

func (s *Server) pushReply(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, engine.ErrPushNotFound):
		writeJSON(w, http.StatusNotFound, map[string]any{"ok": false, "error": err.Error()})
	case errors.Is(err, engine.ErrPushPaused):
		writeJSON(w, http.StatusConflict, map[string]any{"ok": false, "error": err.Error()})
	case err != nil:
		writeJSON(w, http.StatusInternalServerError, map[string]any{"ok": false, "error": "sunucu hatası"})
	default:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
	}
}

// events canlı olay akışı (Server-Sent Events).
func (s *Server) events(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	// Kullanıcı başına ve genel eşzamanlı bağlantı sınırı: kanal/gorutin
	// ayrılmadan önce kontrol edilir (aksi halde tek kullanıcı sınırsız SSE
	// açıp kaynak tüketebilirdi).
	ch, unsubscribe, ok := s.hub.Subscribe(u.ID)
	if !ok {
		writeError(w, http.StatusTooManyRequests, "Çok fazla eşzamanlı canlı bağlantı; açık sekmelerden birini kapatın")
		return
	}
	defer unsubscribe()

	rc := http.NewResponseController(w)
	// Bu bağlantı uzun ömürlü; sunucunun genel okuma/yazma süre sınırları
	// uygulanmaz. (Okuma sınırı dolunca net/http isteğin context'ini iptal
	// ederek akışı keser.)
	rc.SetReadDeadline(time.Time{})
	rc.SetWriteDeadline(time.Time{})
	// Yazmalar yine de süre sınırlıdır: her yazma öncesi kısa bir süre tanınır
	// (sseWriteTimeout); veri almayan yarı açık istemci sonsuza dek eşzamanlı
	// bağlantı kotasında yer tutmaz.
	write := func(format string, a ...any) bool {
		rc.SetWriteDeadline(time.Now().Add(sseWriteTimeout))
		if _, err := fmt.Fprintf(w, format, a...); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

	h := w.Header()
	h.Set("Content-Type", "text/event-stream")
	h.Set("Cache-Control", "no-cache, no-transform")
	h.Set("X-Accel-Buffering", "no")
	w.WriteHeader(http.StatusOK)

	vis := visibleTo(u)
	lang := streamLang(u, r) // mesajlar bu bağlantının diline çevrilir (bkz. localizeEvent)
	var groups map[int64]bool
	if !canSeeConfig(u) {
		// İzleyici: canlı olay mesajları da temizlenir (grup kimlikleri bağlantı başında alınır).
		groups, _ = s.groupIDs(r)
	}

	if !write("retry: 5000\n\n") {
		return
	}
	// Cloudflare ve proxy'ler boşta kalan bağlantıyı kesmesin diye düzenli yorum
	// satırı. Aynı anda erişim yeniden doğrulanır: oturum kapatılan, anahtarı
	// iptal edilen, devre dışı bırakılan veya yetkisi değişen kullanıcının açık
	// akışı eski yetkiyle olay almaya devam etmez.
	every := s.sseRecheck
	if every <= 0 {
		every = 25 * time.Second
	}
	keepAlive := time.NewTicker(every)
	defer keepAlive.Stop()
	scopeC := s.scopeSig.wait()
	recheck := func() bool {
		cur, _, ok := s.authenticate(r)
		if !ok || cur.ID != u.ID || cur.MustChangePassword ||
			store.RoleRank(cur.Role) < store.RoleRank(store.RoleViewer) {
			return false
		}
		u = cur
		vis = visibleTo(u)
		lang = streamLang(u, r) // dil tercihi bağlantı açıkken değişmiş olabilir
		if !canSeeConfig(u) {
			if g, err := s.groupIDs(r); err == nil {
				groups = g
			}
		} else {
			groups = nil
		}
		return true
	}
	for {
		select {
		case <-r.Context().Done():
			return
		case msg, open := <-ch:
			if !open {
				return // aynı kullanıcının daha yeni bir akışı için kapatıldı
			}
			// select hazır durumlar arasında rastgele seçer: kapsam sinyali
			// bu olaydan önce geldiyse olay yeni kapsamla süzülür.
			select {
			case <-scopeC:
				scopeC = s.scopeSig.wait()
				if !recheck() {
					return
				}
			default:
			}
			if !vis.all {
				if !eventVisible(msg, vis) {
					continue
				}
				msg = trimEventIDs(msg, vis)
			}
			if msg = viewerEvent(u, msg, groups); msg == nil {
				continue
			}
			msg = localizeEvent(lang, msg)
			if !write("data: %s\n\n", msg) {
				return
			}
		case <-scopeC:
			// Kapsam değişti: bir sonraki olay eski kapsamla süzülmesin.
			scopeC = s.scopeSig.wait()
			if !recheck() {
				return
			}
		case <-keepAlive.C:
			if !recheck() || !write(": ping\n\n") {
				return
			}
		}
	}
}

// sseWriteTimeout canlı akışta tek bir yazmanın en uzun süresi.
const sseWriteTimeout = 30 * time.Second

// trimEventIDs elle olay yükündeki monitor_ids listesinden kısıtlı
// kullanıcının göremediği izleyicileri çıkarır; olay görünür olsa da başka
// izleyicilerin kimlikleri sızmaz. Diğer olaylar aynen döner.
func trimEventIDs(msg []byte, vis visibility) []byte {
	var ev struct {
		Type string                     `json:"type"`
		Data map[string]json.RawMessage `json:"data"`
	}
	if json.Unmarshal(msg, &ev) != nil {
		return msg
	}
	if ev.Type == "maintenance" {
		// Kısıtlı kullanıcıya yalnız bakım kimliği gider (arayüz bunu kullanır).
		out, err := json.Marshal(map[string]any{"type": ev.Type, "data": map[string]json.RawMessage{"maintenance_id": ev.Data["maintenance_id"]}})
		if err != nil {
			return msg
		}
		return out
	}
	if ev.Type != "incident" {
		return msg
	}
	raw, ok := ev.Data["monitor_ids"]
	if !ok {
		return msg
	}
	var ids []int64
	if json.Unmarshal(raw, &ids) != nil {
		return msg
	}
	keep := make([]int64, 0, len(ids))
	for _, id := range ids {
		if vis.can(id) {
			keep = append(keep, id)
		}
	}
	if len(keep) == len(ids) {
		return msg
	}
	ev.Data["monitor_ids"], _ = json.Marshal(keep)
	out, err := json.Marshal(ev)
	if err != nil {
		return msg
	}
	return out
}

// eventVisible kısıtlı kullanıcı için olayın izinli bir monitöre ait olup
// olmadığını söyler; monitöre bağlı olmayan olaylar gönderilmez.
func eventVisible(msg []byte, vis visibility) bool {
	var ev struct {
		Type string `json:"type"`
		Data struct {
			MonitorID  int64   `json:"monitor_id"`
			ID         int64   `json:"id"` // "server" olayında sunucunun kimliği
			Kind       string  `json:"kind"`
			ServerID   int64   `json:"server_id"`
			MonitorIDs []int64 `json:"monitor_ids"`
			// "maintenance" olayının hedefleri (maintenanceChanged)
			AllMonitors bool    `json:"all_monitors"`
			AllServers  bool    `json:"all_servers"`
			ServerIDs   []int64 `json:"server_ids"`
		} `json:"data"`
	}
	if json.Unmarshal(msg, &ev) != nil {
		return false
	}
	// Bakım değişikliği: kısıtlı kullanıcıya yalnız gördüğü bir izleyiciye ya da
	// sunucuya dokunan (ya da tümünü kapsayan) bakım gider; başka müşterinin
	// bakımının varlığı ve kimliği sızmaz.
	if ev.Type == "maintenance" {
		if ev.Data.AllMonitors || ev.Data.AllServers {
			return true
		}
		for _, id := range ev.Data.MonitorIDs {
			if vis.can(id) {
				return true
			}
		}
		for _, id := range ev.Data.ServerIDs {
			if vis.canServer(id) {
				return true
			}
		}
		return false
	}
	// Olay güncellemesi yalnızca kimlik ve sahiplik taşır (publishIncident);
	// görünürlük canSeeIncident ile aynı kural: elle olay herkese (müşteri
	// kapsamlıya yalnız etkilenen izleyicisi kapsamdaysa), sunucu olayı sunucu
	// iznine, mesh hiçbir kısıtlı kullanıcıya, diğerleri izleyici iznine bağlı.
	if ev.Type == "incident" {
		switch {
		case ev.Data.Kind == store.IncidentManual:
			if !vis.scoped {
				return true
			}
			for _, id := range ev.Data.MonitorIDs {
				if vis.can(id) {
					return true
				}
			}
			return false
		case ev.Data.Kind == store.IncidentMesh:
			return false
		case store.IsServerIncident(ev.Data.Kind):
			return ev.Data.ServerID != 0 && vis.canServer(ev.Data.ServerID)
		}
		return ev.Data.MonitorID != 0 && vis.can(ev.Data.MonitorID)
	}
	// Sunucu olayı yalnızca kendisine atanmış sunucu için gider.
	if ev.Type == "server" {
		return ev.Data.ID != 0 && vis.canServer(ev.Data.ID)
	}
	return ev.Data.MonitorID != 0 && vis.can(ev.Data.MonitorID)
}
