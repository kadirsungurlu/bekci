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

// Keycloak sağlık izleyicisi: yönetim portundaki (varsayılan 9000,
// Keycloak 25 öncesinde ana port) MicroProfile Health uçları okunur.
//   - ready:   /health/ready (veritabanı bağlantı havuzu vb.)
//   - live:    /health/live
//   - started: /health/started
// Yanıt {"status":"UP|DOWN","checks":[{"name","status"}]}; DOWN olan
// alt denetimlerin adları iletide gösterilir. Uçlar KC_HEALTH_ENABLED=true
// olmadan kapalıdır (404).

type KeycloakConfig struct {
	URL       string `json:"url"`            // ör. http://keycloak:9000 (yol öneki olabilir)
	Mode      string `json:"mode,omitempty"` // ready (varsayılan), live, started
	IgnoreTLS bool   `json:"ignore_tls"`
}

type keycloakChecker struct{}

func init() { Register("keycloak", keycloakChecker{}) }

func (keycloakChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KeycloakConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Keycloak yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Keycloak adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Keycloak adresinde sorgu ya da kimlik olmamalı")
	}
	// Kullanıcı ucu da yapıştırmış olabilir: /health/... soneki atılır.
	for _, s := range []string{"/health/ready", "/health/live", "/health/started", "/health"} {
		if strings.HasSuffix(c.URL, s) {
			c.URL = strings.TrimSuffix(c.URL, s)
			break
		}
	}
	switch c.Mode {
	case "":
		c.Mode = "ready"
	case "ready", "live", "started":
	default:
		return nil, invalid("Geçersiz Keycloak denetim kipi")
	}
	return encode(c), nil
}

func (keycloakChecker) Target(raw json.RawMessage) string {
	var c KeycloakConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type keycloakHealth struct {
	Status string `json:"status"`
	Checks []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
	} `json:"checks"`
}

func (keycloakChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KeycloakConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/health/"+c.Mode, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	resp.Body.Close()
	return keycloakVerdict(c.Mode, resp.StatusCode, body, time.Since(start).Milliseconds())
}

// keycloakVerdict yanıtı değerlendirir (saf).
func keycloakVerdict(mode string, code int, body []byte, ping int64) Result {
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: "Keycloak sağlık ucu bulunamadı (HTTP 404): KC_HEALTH_ENABLED=true olmalı, Keycloak 25 ve sonrasında adres yönetim portu (9000) olmalı"}
	}
	var h keycloakHealth
	if err := json.Unmarshal(body, &h); err != nil || (h.Status != "UP" && h.Status != "DOWN") {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Keycloak sağlık ucu gibi görünmüyor (HTTP %d)", code)}
	}
	var bad []string
	for _, ch := range h.Checks {
		if ch.Status != "UP" {
			name := strings.TrimSpace(ch.Name)
			if name == "" {
				name = "?"
			}
			bad = append(bad, name)
		}
	}
	if h.Status == "UP" && code == http.StatusOK {
		// Keycloak 26 veritabanı denetimini /health/ready'ye yalnız metrikler
		// açıkken ekler; yoksa veritabanı düşse de UP döner (SAĞLAM-4d ölçümü).
		if mode == "" || mode == "ready" {
			db := false
			for _, ch := range h.Checks {
				if strings.Contains(strings.ToLower(ch.Name), "database") {
					db = true
				}
			}
			if !db {
				return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Keycloak sağlıklı (%d denetim); veritabanı denetimi yok: KC_METRICS_ENABLED=true olmalı", len(h.Checks))}
			}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Keycloak sağlıklı (%d denetim)", len(h.Checks))}
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Keycloak sağlıksız: %s (HTTP %d)", strings.Join(bad, ", "), code)}
	}
	return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Keycloak sağlıksız (HTTP %d)", code)}
}
