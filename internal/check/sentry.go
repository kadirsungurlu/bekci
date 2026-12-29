package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Sentry (kendi barındırılan) izleyicisi. Kimliksiz GET /_health/?full=1
// okunur: Sentry'nin sağlık ara katmanı problems (kritik sorunlar) listesini
// ve healthy (denetim adı -> bool) eşlemini döner, sorun varsa HTTP 500.
// problems boş değilse ya da healthy'de false olan denetim varsa down, ilk 5
// sorun iletide. Eski sürümler full parametresini tanımazsa düz "ok" döner,
// çalışıyor sayılır. İsteğe bağlı Bearer belirteciyle GET /api/0/ okunur:
// auth boşsa (belirteç reddedildi) down; bu, web işçisinin veritabanına
// ulaştığını da sınar. Sürüm yanıtın X-Sentry-Version başlığında varsa
// iletiye eklenir (25.7.0 bu başlığı göndermiyor, ölçüm SAĞLAM-91). Yalnız okuma; yönlendirme izlenmez, belirteç iletiye girmez.

type SentryConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type sentryChecker struct{}

func init() { Register("sentry", sentryChecker{}) }

func (sentryChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SentryConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/organizations/<org>/issues/?project=1,
	// /settings/..., /auth/login/...) köke iner; yoksa Sentry giriş sayfasına
	// yönlendirir ve izleyici "yönlendirdi" ile düşerdi (SAĞLAM-91, 25.7.0).
	c.URL = panoAdresi(c.URL, "/_health", "/api/0")
	c.URL = panoKoku(c.URL, "organizations", "settings", "auth", "manage", "account", "onboarding", "issues")
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/_health"), "/")
	if c.URL == "" {
		return nil, invalid("Sentry adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Sentry adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 512 || strings.ContainsAny(c.Token, "\r\n ") {
		return nil, invalid("Sentry belirteci geçersiz")
	}
	return encode(c), nil
}

func (sentryChecker) Target(raw json.RawMessage) string {
	var c SentryConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// sentryProblem sorun öğesi: eski sürümde düz metin, yenisinde nesne olabilir.
func sentryProblem(raw json.RawMessage) string {
	var s string
	if json.Unmarshal(raw, &s) == nil {
		return strings.TrimSpace(s)
	}
	var o struct {
		Message string `json:"message"`
		ID      string `json:"id"`
	}
	if json.Unmarshal(raw, &o) == nil {
		if m := strings.TrimSpace(o.Message); m != "" {
			return m
		}
		return strings.TrimSpace(o.ID)
	}
	return ""
}

// sentryHealth /_health/?full=1 yanıtını değerlendirir (saf).
func sentryHealth(code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusNotFound:
		return false, "Sentry sağlık ucu bulunamadı (HTTP 404): adres Sentry web adresi olmalı"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Sentry yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK && code != http.StatusInternalServerError:
		return false, fmt.Sprintf("Sentry sağlık yanıtı HTTP %d", code)
	}
	trim := strings.TrimSpace(string(body))
	if code == http.StatusOK && strings.EqualFold(trim, "ok") {
		return true, "Sentry çalışıyor"
	}
	var h struct {
		Problems []json.RawMessage `json:"problems"`
		Healthy  map[string]bool   `json:"healthy"`
	}
	if json.Unmarshal(body, &h) != nil || (h.Problems == nil && h.Healthy == nil) {
		if code == http.StatusInternalServerError {
			return false, fmt.Sprintf("Sentry sağlık yanıtı HTTP %d", code)
		}
		return false, "Sentry sağlık yanıtı okunamadı: adres Sentry olmayabilir"
	}
	var probs []string
	for _, p := range h.Problems {
		if s := sentryProblem(p); s != "" {
			probs = append(probs, truncate(s, 120))
		}
	}
	if len(probs) == 0 {
		keys := make([]string, 0, len(h.Healthy))
		for k := range h.Healthy {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if !h.Healthy[k] {
				probs = append(probs, truncate(k, 60))
			}
		}
	}
	if len(probs) == 0 && code == http.StatusInternalServerError {
		return false, fmt.Sprintf("Sentry sağlık yanıtı HTTP %d", code)
	}
	if len(probs) > 0 {
		list := strings.Join(probs, "; ")
		if len(probs) > 5 {
			list = strings.Join(probs[:5], "; ") + "; ..."
		}
		return false, fmt.Sprintf("Sentry %d sorun bildiriyor: %s", len(probs), list)
	}
	return true, fmt.Sprintf("Sentry sağlıklı: %d denetim", len(h.Healthy))
}

// sentryAPI /api/0/ yanıtını değerlendirir (saf).
func sentryAPI(code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Sentry belirteci reddetti (HTTP %d)", code)
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Sentry yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Sentry API yanıtı HTTP %d", code)
	}
	var a struct {
		Auth json.RawMessage `json:"auth"`
	}
	if json.Unmarshal(body, &a) != nil {
		return false, "Sentry API yanıtı okunamadı"
	}
	if len(a.Auth) == 0 || string(a.Auth) == "null" {
		return false, "Sentry belirteci reddetti"
	}
	return true, "API belirteci geçerli"
}

func (sentryChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SentryConfig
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
	version := ""
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		if v := strings.TrimSpace(resp.Header.Get("X-Sentry-Version")); v != "" && version == "" {
			version = truncate(v, 40)
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/_health/?full=1", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	ok, msg := sentryHealth(code, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	parts := []string{msg}
	if c.Token != "" {
		code, body, err := get("/api/0/", true)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		aok, amsg := sentryAPI(code, body)
		if !aok {
			return Result{Up: false, PingMs: ping, Message: amsg}
		}
		parts = append(parts, amsg)
	}
	if version != "" {
		parts = append(parts, fmt.Sprintf("Sentry sürümü %s", version))
	}
	return Result{Up: true, PingMs: ping, Message: strings.Join(parts, "; ")}
}
