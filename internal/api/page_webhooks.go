package api

// Durum sayfası webhook / Slack aboneleri (ÜRÜN-27).
//
// Sayfayı düzenleyen (editör+) adres ekler; e-posta aboneleriyle aynı
// birleştirme penceresi (subFlush) kullanılır, pencere başına abone başına tek
// istek. kind webhook: JSON gövde, X-Bekci-Signature: t=<unix>,v1=<hex>
// (HMAC-SHA256, anahtar = abonenin sırrı, ileti = "<t>.<gövde>"); sır yalnız
// ekleme yanıtında bir kez gösterilir. kind slack: Slack gelen webhook
// {"text": ...}. Bağlantı netguard denetimli; yönlendirme izlenmez; editör iç
// ağ adresi giremez (GUV-O4a; yönetici girebilir).

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func init() {
	RegisterRoutes(func(s *Server, mux *http.ServeMux) {
		mux.Handle("GET /api/status-pages/{id}/webhooks", s.editor(s.listPageWebhooks))
		mux.Handle("POST /api/status-pages/{id}/webhooks", s.editor(s.createPageWebhook))
		mux.Handle("DELETE /api/status-pages/{id}/webhooks/{wid}", s.editor(s.deletePageWebhook))
	})
}

// pageWebhookClient abone isteklerinin istemcisi (testler değiştirir).
var pageWebhookClient = &http.Client{
	Timeout: 10 * time.Second,
	Transport: &http.Transport{
		DialContext:         netguard.Dialer(net.Dialer{Timeout: 5 * time.Second}).DialContext,
		TLSHandshakeTimeout: 5 * time.Second,
		Proxy:               nil,
	},
	CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
}

var errWebhookURL = errors.New("Geçerli bir http(s) adresi girin")

// validWebhookURL adresi denetler; slack için hooks.slack.com zorunlu.
func validWebhookURL(kind, raw string) (*url.URL, error) {
	if len(raw) > 2000 {
		return nil, errWebhookURL
	}
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.User != nil {
		return nil, errWebhookURL
	}
	if kind == "slack" && (u.Scheme != "https" || !strings.EqualFold(u.Hostname(), "hooks.slack.com")) {
		return nil, errors.New("Slack adresi https://hooks.slack.com/... olmalı")
	}
	return u, nil
}

func (s *Server) listPageWebhooks(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	if _, err := s.store.GetPage(r.Context(), id); err != nil {
		s.dbError(w, err)
		return
	}
	list, err := s.store.ListPageWebhooks(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (s *Server) createPageWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	var in struct {
		Kind string `json:"kind"`
		URL  string `json:"url"`
	}
	if !readJSON(w, r, &in) {
		return
	}
	if in.Kind != "webhook" && in.Kind != "slack" {
		writeError(w, http.StatusBadRequest, "Tür webhook ya da slack olmalı")
		return
	}
	u, err := validWebhookURL(in.Kind, in.URL)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if userFrom(r).Role != store.RoleAdmin && internalTarget(r.Context(), u.Hostname()) {
		writeError(w, http.StatusForbidden, "İç ağ adresine webhook yalnız yönetici ekleyebilir")
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	n, err := s.store.CountPageWebhooks(r.Context(), id)
	if err != nil {
		s.dbError(w, err)
		return
	}
	if n >= store.MaxPageWebhooks {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("Bir sayfada en çok %d webhook olabilir", store.MaxPageWebhooks))
		return
	}
	hook := store.PageWebhook{PageID: id, Kind: in.Kind, URL: u.String(), CreatedAt: s.now().Unix()}
	if in.Kind == "webhook" {
		b := make([]byte, 24)
		_, _ = rand.Read(b)
		hook.Secret = "whsec_" + hex.EncodeToString(b)
	}
	if err := s.store.CreatePageWebhook(r.Context(), &hook); err != nil {
		s.dbError(w, err)
		return
	}
	s.audit(r, store.User{}, "status_page.webhook_add", "status_page", id, p.Title, in.Kind+" "+u.Host)
	writeJSON(w, http.StatusCreated, struct {
		store.PageWebhook
		Secret string `json:"secret,omitempty"`
	}{hook, hook.Secret})
}

func (s *Server) deletePageWebhook(w http.ResponseWriter, r *http.Request) {
	id, ok := pathID(w, r)
	if !ok {
		return
	}
	wid, err := strconv.ParseInt(r.PathValue("wid"), 10, 64)
	if err != nil || wid <= 0 {
		writeError(w, http.StatusNotFound, "Bulunamadı")
		return
	}
	p, err := s.store.GetPage(r.Context(), id)
	if err == nil {
		err = s.store.DeletePageWebhook(r.Context(), id, wid)
	}
	if err != nil {
		s.dbError(w, err)
		return
	}
	s.subs.forget(-wid)
	s.audit(r, store.User{}, "status_page.webhook_delete", "status_page", id, p.Title, strconv.FormatInt(wid, 10))
	w.WriteHeader(http.StatusNoContent)
}

// subActive sayfa güncellemeleri birikmeli mi: yayında ve e-posta aboneliği
// açık ya da en az bir webhook abonesi var.
func (s *Server) subActive(ctx context.Context, p store.StatusPage) bool {
	if !p.Published {
		return false
	}
	if p.Subscriptions {
		return true
	}
	n, err := s.store.CountPageWebhooks(ctx, p.ID)
	return err == nil && n > 0
}

// webhookEvent gövdedeki tek güncelleme.
type webhookEvent struct {
	Kind string `json:"kind"`
	Name string `json:"name"`
	Text string `json:"text"`
	At   string `json:"at"`
}

// webhookBody abonelere giden gövde (kind'e göre).
func webhookBody(kind string, p store.StatusPage, pageURL string, items []subItem) []byte {
	lang := i18n.Or(p.Lang)
	evs := make([]webhookEvent, 0, len(items))
	lines := make([]string, 0, len(items)+2)
	for _, it := range items {
		t := i18n.T(lang, "mail.sub.kind."+it.kind, it.name)
		at := it.at.UTC().Format(time.RFC3339)
		evs = append(evs, webhookEvent{Kind: it.kind, Name: it.name, Text: t, At: at})
		lines = append(lines, "• "+t+" ("+it.at.UTC().Format("2006-01-02 15:04 UTC")+")")
	}
	if kind == "slack" {
		head := "*" + slackEscape(p.Title) + "*"
		if pageURL != "" {
			head = "*<" + pageURL + "|" + slackEscape(p.Title) + ">*"
		}
		for i := range lines {
			lines[i] = slackEscape(lines[i])
		}
		b, _ := json.Marshal(map[string]string{"text": head + "\n" + strings.Join(lines, "\n")})
		return b
	}
	b, _ := json.Marshal(map[string]any{
		"page":   map[string]string{"slug": p.Slug, "title": p.Title, "url": pageURL},
		"events": evs,
	})
	return b
}

// slackEscape Slack mrkdwn denetim karakterlerini kaçar.
func slackEscape(s string) string {
	return strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;").Replace(s)
}

// webhookSignature X-Bekci-Signature değeri.
func webhookSignature(secret string, t int64, body []byte) string {
	ts := strconv.FormatInt(t, 10)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(ts + "."))
	mac.Write(body)
	return "t=" + ts + ",v1=" + hex.EncodeToString(mac.Sum(nil))
}

// subFlushWebhooks pencere sonunda sayfanın webhook abonelerine gönderir.
func (s *Server) subFlushWebhooks(ctx context.Context, p store.StatusPage, items []subItem) {
	if !p.Published {
		return
	}
	hooks, err := s.store.ListPageWebhooks(ctx, p.ID)
	if err != nil {
		s.log.Error("webhook abonesi: okunamadı", "sayfa", p.Slug, "hata", err)
		return
	}
	if len(hooks) == 0 {
		return
	}
	pageURL := ""
	if p.CustomDomain != "" {
		pageURL = "https://" + p.CustomDomain + "/"
	} else if base, ok := s.knownBase(ctx, ""); ok {
		pageURL = base + "/durum/" + p.Slug
	}
	for _, h := range hooks {
		now := s.now()
		if !s.subs.allowSend(-h.ID, now) {
			s.log.Warn("webhook abonesi saatlik sınırı aştı; atlandı", "sayfa", p.Slug, "abone", h.ID)
			continue
		}
		body := webhookBody(h.Kind, p, pageURL, items)
		errText := s.sendPageWebhook(ctx, h, body, now)
		if errText != "" {
			s.log.Warn("webhook abonesine gönderilemedi", "sayfa", p.Slug, "abone", h.ID, "hata", errText)
		}
		_ = s.store.SetPageWebhookResult(ctx, h.ID, now.Unix(), errText)
	}
}

// sendPageWebhook tek isteği yapar; hata metni (boş: başarılı) döner. Hata
// metninde adres yer almaz (Slack adresi sırdır).
func (s *Server) sendPageWebhook(ctx context.Context, h store.PageWebhook, body []byte, now time.Time) string {
	rctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(rctx, http.MethodPost, h.URL, bytes.NewReader(body))
	if err != nil {
		return "geçersiz adres"
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Bekci-Webhook")
	if h.Kind == "webhook" && h.Secret != "" {
		req.Header.Set("X-Bekci-Signature", webhookSignature(h.Secret, now.Unix(), body))
	}
	resp, err := pageWebhookClient.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		if errors.Is(err, netguard.ErrBlocked) {
			return "adres engelli"
		}
		return truncRunes(err.Error(), 200)
	}
	_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode > 299 {
		return "HTTP " + strconv.Itoa(resp.StatusCode)
	}
	return ""
}

func truncRunes(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n])
}
