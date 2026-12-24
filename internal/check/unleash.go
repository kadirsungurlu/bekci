package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Unleash özellik bayrağı sunucusu (varsayılan 4242). Kimliksiz GET /health
// {"health":"GOOD"} döner; 200 değilse ya da health GOOD değilse down.
// /health ve /ready veritabanı durunca da GOOD kalır (8.x'te ölçüldü); bu yüzden
// ardından veritabanına dokunan kimliksiz GET /auth/reset/validate okunur
// (yanlış belirteç: sağlıklıyken 401, veritabanı yokken yanıtsız). Yalnız zaman
// aşımı ve 5xx kesintidir. edge açıksa Unleash
// Edge'in GET /internal-backstage/ready ucu okunur: {"status":"READY"} beklenir,
// Edge üst Unleash'ten bayrakları çekemediyse 503 NOT_READY döner.
// Yönlendirme izlenmez.

type UnleashConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:4242
	Edge      bool   `json:"edge,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type unleashChecker struct{}

func init() { Register("unleash", unleashChecker{}) }

func (unleashChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UnleashConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "health", "ready", "internal-backstage", "api", "admin", "login", "projects", "playground", "applications", "insights", "search", "personal", "profile")
	if c.URL == "" {
		return nil, invalid("Unleash adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Unleash adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (unleashChecker) Target(raw json.RawMessage) string {
	var c UnleashConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (unleashChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UnleashConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	path, want, name := "/health", "GOOD", "Unleash"
	if c.Edge {
		path, want, name = "/internal-backstage/ready", "READY", "Unleash Edge"
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
	if err != nil {
		return down(err.Error())
	}
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	ping := time.Since(start).Milliseconds()
	var h struct {
		Health string `json:"health"`
		Status string `json:"status"`
	}
	parsed := json.Unmarshal(body, &h) == nil
	state := h.Health
	if c.Edge || state == "" {
		state = h.Status
	}
	state = truncate(strings.TrimSpace(state), 80)
	code := resp.StatusCode
	switch {
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s sağlık ucu bulunamadı (HTTP 404): adresi denetleyin", name)}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s yönlendirdi (HTTP %d): adresi denetleyin", name, code)}
	case code != http.StatusOK && state != "":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s sağlıksız (HTTP %d): %s", name, code, state)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s yanıtı HTTP %d", name, code)}
	case !parsed:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s yanıtı okunamadı", name)}
	case !strings.EqualFold(state, want):
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s durumu: %s", name, state)}
	}
	if !c.Edge {
		if msg := unleashDB(ctx, client, c.URL); msg != "" {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", name)}
}

// unleashDBWait veritabanı yoklamasının en uzun süresi (testte kısalır).
var unleashDBWait = 5 * time.Second

// unleashDB veritabanı yanıt vermiyorsa iletiyi, yoksa boş döner. Denetim
// süresinden kalan pay çok kısaysa sonuç çıkarılmaz.
func unleashDB(ctx context.Context, client *http.Client, base string) string {
	if d, ok := ctx.Deadline(); ok && time.Until(d) < unleashDBWait/2 {
		return ""
	}
	dbCtx, cancel := context.WithTimeout(ctx, unleashDBWait)
	defer cancel()
	req, err := http.NewRequestWithContext(dbCtx, http.MethodGet, base+"/auth/reset/validate?token=bekci", nil)
	if err != nil {
		return ""
	}
	resp, err := client.Do(req)
	if err != nil {
		if dbCtx.Err() == context.DeadlineExceeded {
			return "Unleash ayakta ama veritabanı yanıt vermiyor"
		}
		return ""
	}
	defer resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Sprintf("Unleash ayakta ama veritabanı sorgusu başarısız (HTTP %d)", resp.StatusCode)
	}
	return ""
}
