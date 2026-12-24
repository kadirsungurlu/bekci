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

// LiteLLM vekil (proxy) izleyicisi (varsayılan 4000).
// GET /health/readiness (kimliksiz) 200 değilse ya da status connected/healthy
// değilse down; veritabanı bağlantısı koptuğunda LiteLLM 503 verir.
// require_db: db alanı "connected" değilse down (veritabanı hiç yapılandırılmamışsa
// LiteLLM "Not connected" yazar). check_models: GET /health (yönetici anahtarı
// ister, her modele gerçek bir istek gönderir) unhealthy_count > max_unhealthy
// ise down. Anahtar verilip check_models kapalıysa GET /v1/models ile anahtar
// denenir (401/403 down): /health/readiness anahtarı hiç okumaz. Kimlik: isteğe bağlı Bearer (master key).

type LiteLLMConfig struct {
	URL          string `json:"url"` // ör. http://10.0.0.5:4000
	RequireDB    bool   `json:"require_db,omitempty"`
	CheckModels  bool   `json:"check_models,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy,omitempty"`
	Token        string `json:"token,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type litellmChecker struct{}

func init() { Register("litellm", litellmChecker{}) }

func (litellmChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LiteLLMConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "ui", "health")
	if c.URL == "" {
		return nil, invalid("LiteLLM adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("LiteLLM adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 10000 {
		return nil, invalid("Sağlıksız model sınırı 0 ile 10000 arasında olmalı")
	}
	if !c.CheckModels {
		c.MaxUnhealthy = 0
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("LiteLLM anahtarı geçersiz")
	}
	return encode(c), nil
}

func (litellmChecker) Target(raw json.RawMessage) string {
	var c LiteLLMConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (litellmChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LiteLLMConfig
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
	start := time.Now()
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if auth && c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	httpMsg := func(code int) string {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return fmt.Sprintf("LiteLLM kimlik reddedildi (HTTP %d)", code)
		case code == http.StatusNotFound:
			return "LiteLLM ucu bulunamadı (HTTP 404): adresi denetleyin"
		case code >= 300 && code < 400:
			return fmt.Sprintf("LiteLLM yönlendirdi (HTTP %d): adresi denetleyin", code)
		}
		return fmt.Sprintf("LiteLLM yanıtı HTTP %d", code)
	}

	code, body, err := get("/health/readiness", false)
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	if code == http.StatusServiceUnavailable {
		return Result{Up: false, PingMs: ping, Message: "LiteLLM hazır değil (HTTP 503): veritabanı bağlantısını denetleyin"}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
	}
	var rd struct {
		Status  string `json:"status"`
		DB      string `json:"db"`
		Version string `json:"litellm_version"`
	}
	if json.Unmarshal(body, &rd) != nil {
		return Result{Up: false, PingMs: ping, Message: "LiteLLM yanıtı çözümlenemedi: /health/readiness JSON değil"}
	}
	st := strings.ToLower(strings.TrimSpace(rd.Status))
	if st != "connected" && st != "healthy" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("LiteLLM hazır değil: %s", truncate(rd.Status, 60))}
	}
	if c.RequireDB && !strings.EqualFold(strings.TrimSpace(rd.DB), "connected") {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("LiteLLM veritabanı bağlı değil: %s", truncate(rd.DB, 60))}
	}
	ver := truncate(strings.TrimSpace(rd.Version), 40)
	if c.CheckModels {
		code, body, err := get("/health", true)
		if err != nil {
			return fail(err)
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
		var h struct {
			Healthy   *int `json:"healthy_count"`
			Unhealthy *int `json:"unhealthy_count"`
			Bad       []struct {
				Model string `json:"model"`
			} `json:"unhealthy_endpoints"`
		}
		if json.Unmarshal(body, &h) != nil || h.Healthy == nil || h.Unhealthy == nil {
			return Result{Up: false, PingMs: ping, Message: "LiteLLM yanıtı çözümlenemedi: /health sayıları yok"}
		}
		if *h.Unhealthy > c.MaxUnhealthy {
			first := ""
			if len(h.Bad) > 0 {
				first = truncate(h.Bad[0].Model, 80)
			}
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("LiteLLM sağlıksız model: %d (sınır %d, sağlıklı %d) %s", *h.Unhealthy, c.MaxUnhealthy, *h.Healthy, first)}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("LiteLLM hazır: %d model sağlıklı, %d sağlıksız", *h.Healthy, *h.Unhealthy)}
	}
	if c.Token != "" {
		code, _, err := get("/v1/models", true)
		if err != nil {
			return fail(err)
		}
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
	}
	if ver != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("LiteLLM hazır (sürüm %s)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: "LiteLLM hazır"}
}
