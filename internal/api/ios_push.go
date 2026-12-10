package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/apns"
	"github.com/kadirsungurlu/bekci/internal/notify"
)

// iOS bildirim kanalı (notify/ios.go) gönderimi. İki yol:
//  1. DOĞRUDAN: APNS_KEY_FILE + APNS_KEY_ID + APNS_TEAM_ID (isteğe bağlı
//     APNS_TOPIC) ayarlıysa panel APNs'ye kendisi gönderir.
//  2. RÖLE: anahtar yoksa ve RELAY_URL ayarlıysa röleye POST. Röle anahtarı
//     RELAY_KEY, yoksa panel ilk kullanımda kendi üretir. Sözleşme docs/PUSH-ROLE.md.
// İkisi de yoksa kanal notify.ErrIOSNotConfigured döner.

// Bildirim kategorileri; eylemleri iOS uygulaması tanımlar (PushManager.swift).
const (
	iosCategoryIncident = "BEKCI_INCIDENT" // ONAYLA + 1 SAAT ERTELE
	iosCategoryResolved = "BEKCI_RESOLVED"
	iosCategoryInfo     = "BEKCI_INFO"
)

type iosState struct {
	once   sync.Once
	direct *apns.Client
	err    error // doğrudan yapılandırma hatası (anahtar okunamadı vb.)
	// override testte sahte gönderici.
	override apns.Sender
}

// iosTransport etkin gönderim yolu ve adı (direct | relay).
func (s *Server) iosTransport(ctx context.Context) (apns.Sender, string, error) {
	if s.ios.override != nil {
		return s.ios.override, "test", nil
	}
	s.ios.once.Do(func() {
		if c, ok := apns.ConfigFromEnv(); ok {
			s.ios.direct, s.ios.err = apns.New(c)
			if s.ios.err != nil {
				s.log.Error("APNs anahtarı yüklenemedi", "hata", s.ios.err)
			}
		}
	})
	if s.ios.direct != nil {
		return s.ios.direct, "direct", nil
	}
	if url := strings.TrimSpace(os.Getenv("RELAY_URL")); url != "" {
		key := strings.TrimSpace(os.Getenv("RELAY_KEY"))
		if key == "" {
			var err error
			if key, err = s.store.RelayKey(ctx, apns.NewRelayKey); err != nil {
				return nil, "", err
			}
		}
		r := apns.NewRelay(url, key)
		if s.pushClient != nil {
			r.HTTP = s.pushClient
		}
		return r, "relay", nil
	}
	if s.ios.err != nil {
		return nil, "", fmt.Errorf("%w (%v)", notify.ErrIOSNotConfigured, s.ios.err)
	}
	return nil, "", notify.ErrIOSNotConfigured
}

// iosPanelID panel kimliği (lisans panel_id); yoksa üretilir. Uygulama çok
// panelde bildirimin hangi panelden geldiğini bununla ayırır. Röle bu kimliği
// kullanmaz (röle kimliği anahtardan türetilir, apns.RelayID).
func (s *Server) iosPanelID(ctx context.Context) string {
	if a, err := s.store.LisansOku(ctx); err == nil && a.PanelID != "" {
		return a.PanelID
	}
	if a, err := s.store.LisansHazirla(ctx, s.now()); err == nil {
		return a.PanelID
	}
	return ""
}

// iosPushMode bilgi ucu için: direct | relay | "" (yapılandırılmamış).
func (s *Server) iosPushMode(ctx context.Context) string {
	_, mode, err := s.iosTransport(ctx)
	if err != nil {
		return ""
	}
	return mode
}

// iosPayload olay -> APNs yükü (cihaz diline göre).
func iosPayload(ev notify.Event, panelID string) apns.Notification {
	cat := iosCategoryInfo
	level := "active"
	sound := "default"
	switch {
	case (notify.IsProblemStart(ev.Kind) || ev.Kind == notify.KindReminder) && ev.IncidentID != 0:
		cat, level = iosCategoryIncident, "time-sensitive"
	case notify.IsProblemStart(ev.Kind) || ev.Kind == notify.KindReminder:
		level = "time-sensitive"
	case ev.IncidentID != 0:
		cat, sound = iosCategoryResolved, ""
	}
	thread := pushTag(ev)
	if ev.IncidentID != 0 {
		thread = fmt.Sprintf("inc-%d", ev.IncidentID)
	}
	p := map[string]any{
		"aps": apns.Aps{Alert: &apns.Alert{Title: ev.Title(), Body: pushBody(ev)}, Sound: sound, Category: cat,
			ThreadID: thread, InterruptionLevel: level},
		"kind": ev.Kind,
		"url":  pushURL(ev),
	}
	if panelID != "" {
		p["panel_id"] = panelID
	}
	if ev.IncidentID != 0 {
		p["incident_id"] = ev.IncidentID
	}
	if ev.MonitorID != 0 {
		p["monitor_id"] = ev.MonitorID
	}
	if ev.ProbeID != 0 && ev.MonitorType == "server" {
		p["server_id"] = ev.ProbeID
	}
	b, _ := json.Marshal(p)
	n := apns.Notification{Payload: b, CollapseID: thread, Priority: 10}
	if level != "time-sensitive" {
		n.Priority = 5
	}
	return n
}

// iosLang cihaz dili (tr/en); bilinmiyorsa olayın dili.
func iosLang(locale, def string) string {
	l := strings.ToLower(locale)
	switch {
	case strings.HasPrefix(l, "en"):
		return "en"
	case strings.HasPrefix(l, "tr"):
		return "tr"
	}
	return def
}

// iosSender notify.IOSSender.
type iosSender struct{ s *Server }

// SendIOS kullanıcıların (boş = herkes) kayıtlı cihazlarına gönderir. Kısıtlı
// kullanıcı yalnız görebildiği monitör/sunucu için alır. Geçersiz belirteç
// silinir. Hiçbir cihaza ulaşılamazsa hata döner.
func (p *iosSender) SendIOS(ctx context.Context, users []string, ev notify.Event) error {
	s := p.s
	tr, _, err := s.iosTransport(ctx)
	if err != nil {
		return err
	}
	devs, err := s.store.MobilePushTargets(ctx, users, s.now().Unix())
	if err != nil {
		return err
	}
	if len(devs) == 0 {
		return errors.New("iOS uygulamasında bildirim açmış cihaz yok")
	}
	panelID := s.iosPanelID(ctx)
	allowed := map[int64]bool{}
	sent, failed, targets := 0, 0, 0
	var lastErr error
	for _, d := range devs {
		ok, seen := allowed[d.UserID]
		if !seen {
			u, err := s.store.UserByID(ctx, d.UserID)
			ok = err == nil && pushVisible(u, ev)
			allowed[d.UserID] = ok
		}
		if !ok {
			continue
		}
		targets++
		e := ev
		e.Lang = iosLang(d.Locale, ev.Lang)
		n := iosPayload(e, panelID)
		n.Token, n.Env = d.PushToken, d.PushEnv
		if notify.IsProblemStart(ev.Kind) {
			n.Expiration = s.now().Add(time.Hour)
		}
		sctx, cancel := context.WithTimeout(ctx, pushSendTimeout)
		err := tr.Send(sctx, n)
		cancel()
		if err == nil {
			s.liveActivityStart(ctx, tr, d, e)
		}
		switch {
		case err == nil:
			sent++
		case errors.Is(err, apns.ErrBadToken):
			failed++
			s.store.ClearMobilePushToken(ctx, d.PushToken)
			s.log.Info("iOS push belirteci kaldırıldı (APNs: geçersiz)", "cihaz", d.ID, "kullanıcı", d.UserID)
		default:
			failed++
			lastErr = err
			s.log.Warn("iOS bildirimi gönderilemedi", "cihaz", d.ID, "hata", err)
		}
	}
	if targets == 0 {
		return nil // kimse görmüyor: hata değil
	}
	if sent == 0 && failed > 0 {
		if lastErr != nil {
			return fmt.Errorf("%d cihazın hiçbirine ulaşılamadı: %v", failed, lastErr)
		}
		return fmt.Errorf("%d cihazın hiçbirine ulaşılamadı", failed)
	}
	return nil
}

// POST /api/mobile/push/test: yalnız bu cihaza deneme bildirimi (dakikada 5).
// 503 yapılandırılmamış, 410 belirteç geçersiz (silindi), 409 belirteç yok.
func (s *Server) mobilePushTest(w http.ResponseWriter, r *http.Request) {
	d, ok := s.currentMobileDevice(r)
	if !ok {
		writeError(w, http.StatusBadRequest, "Bu uç yalnızca mobil cihaz belirteciyle kullanılır")
		return
	}
	if ok, wait := s.mobilePushTestLim.allow(strconv.FormatInt(d.ID, 10), s.now()); !ok {
		w.Header().Set("Retry-After", strconv.Itoa(wait))
		writeError(w, http.StatusTooManyRequests, "Çok fazla deneme; biraz sonra tekrar deneyin")
		return
	}
	if d.PushToken == "" {
		writeError(w, http.StatusConflict, "Bu cihazın push kaydı yok")
		return
	}
	tr, mode, err := s.iosTransport(r.Context())
	if err != nil {
		writeError(w, http.StatusServiceUnavailable, err.Error())
		return
	}
	panelID := s.iosPanelID(r.Context())
	ev := notify.Event{Kind: notify.KindTest, MonitorName: "Test", Time: s.now(), Lang: iosLang(d.Locale, userLang(r))}
	n := iosPayload(ev, panelID)
	n.Token, n.Env = d.PushToken, d.PushEnv
	ctx, cancel := context.WithTimeout(r.Context(), pushSendTimeout)
	err = tr.Send(ctx, n)
	cancel()
	switch {
	case err == nil:
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "mode": mode})
	case errors.Is(err, apns.ErrBadToken):
		s.store.ClearMobilePushToken(r.Context(), d.PushToken)
		writeError(w, http.StatusGone, "APNs cihaz belirtecini geçersiz saydı; kayıt silindi")
	default:
		s.log.Warn("iOS deneme bildirimi gönderilemedi", "cihaz", d.ID, "hata", err)
		writeError(w, http.StatusBadGateway, "Bildirim gönderilemedi: "+err.Error())
	}
}
