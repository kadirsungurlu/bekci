package check

import (
	"bytes"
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

// SonarQube izleyicisi. Kimliksiz GET /api/system/status her zaman okunur:
// status UP değilse (STARTING, DOWN, DB_MIGRATION_NEEDED...) down. Sistem
// parolası (X-Sonar-Passcode, sonar.web.systemPasscode) ya da sistem
// yöneticisi belirteci verilirse GET /api/system/health okunur: RED down,
// YELLOW yalnız yellow_down açıkken down; nedenler iletiye eklenir.

type SonarQubeConfig struct {
	URL        string `json:"url"` // ör. https://sonar.example.com
	Passcode   string `json:"passcode,omitempty"`
	Token      string `json:"token,omitempty"`
	YellowDown bool   `json:"yellow_down,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type sonarqubeChecker struct{}

func init() { Register("sonarqube", sonarqubeChecker{}) }

func (sonarqubeChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SonarQubeConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.Passcode = strings.TrimSpace(c.Passcode)
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("SonarQube adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("SonarQube adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("SonarQube adresinde sorgu ya da kimlik olmamalı")
	}
	return encode(c), nil
}

func (sonarqubeChecker) Target(raw json.RawMessage) string {
	var c SonarQubeConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type sonarHealth struct {
	Health string `json:"health"`
	Causes []struct {
		Message string `json:"message"`
	} `json:"causes"`
	Nodes []struct {
		Name   string `json:"name"`
		Health string `json:"health"`
	} `json:"nodes"`
}

// sonarHealthVerdict sağlık yanıtını değerlendirir (saf).
func sonarHealthVerdict(c SonarQubeConfig, version string, h sonarHealth, ping int64) Result {
	var causes []string
	for _, x := range h.Causes {
		if m := strings.TrimSpace(x.Message); m != "" {
			causes = append(causes, m)
		}
	}
	for _, n := range h.Nodes {
		if n.Health != "" && n.Health != "GREEN" {
			causes = append(causes, fmt.Sprintf("düğüm %s %s", n.Name, n.Health))
		}
	}
	if len(causes) > 5 {
		causes = causes[:5]
	}
	extra := ""
	if len(causes) > 0 {
		extra = ": " + strings.Join(causes, "; ")
	}
	ver := ""
	if version != "" {
		ver = " " + version
	}
	switch h.Health {
	case "GREEN":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("SonarQube%s sağlıklı (GREEN)", ver)}
	case "YELLOW":
		if c.YellowDown {
			return Result{Up: false, PingMs: ping, Message: "SonarQube sağlık durumu YELLOW" + extra}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("SonarQube%s çalışıyor, sağlık durumu YELLOW", ver) + extra}
	case "RED":
		return Result{Up: false, PingMs: ping, Message: "SonarQube sağlık durumu RED" + extra}
	}
	return Result{Up: false, PingMs: ping, Message: "SonarQube sağlık yanıtı okunamadı"}
}

func (sonarqubeChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SonarQubeConfig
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
	get := func(path string, auth bool) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			if c.Passcode != "" {
				req.Header.Set("X-Sonar-Passcode", c.Passcode)
			} else {
				// Belirteç kullanıcı adı olarak Basic ile: tüm sürümlerde geçerli
				// (Bearer yalnız 10.0 ve sonrası).
				req.SetBasicAuth(c.Token, "")
			}
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		return resp.StatusCode, body, nil
	}
	code, body, r := get("/api/system/status", false)
	if r != nil {
		return *r
	}
	ping := time.Since(start).Milliseconds()
	var st struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	switch {
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SonarQube yönlendirme döndü (HTTP %d): adres sonar.web.context dahil tam kök olmalı", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Yanıt SonarQube gibi görünmüyor (HTTP 404): adres SonarQube web adresi olmalı (varsayılan 9000, alt yolda sonar.web.context dahil)"}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SonarQube durum ucu yanıt vermedi (HTTP %d)", code)}
	}
	if err := json.Unmarshal(body, &st); err != nil || st.Status == "" {
		if b := bytes.TrimSpace(body); len(b) > 0 && b[0] == '<' {
			// Kök bağlamlı sunucu bilinmeyen alt yola SPA sayfasını 200 ile verir.
			return Result{Up: false, PingMs: ping, Message: "Yanıt SonarQube gibi görünmüyor (HTML sayfası): adres SonarQube kök adresi olmalı (alt yol yalnız sonar.web.context ayarlıysa)"}
		}
		return Result{Up: false, PingMs: ping, Message: "SonarQube durum yanıtı okunamadı"}
	}
	if st.Status != "UP" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SonarQube çalışmıyor: durum %s", st.Status)}
	}
	if c.Passcode == "" && c.Token == "" {
		ver := ""
		if st.Version != "" {
			ver = " " + st.Version
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("SonarQube%s ayakta (UP)", ver)}
	}
	code, body, r = get("/api/system/health", true)
	if r != nil {
		return *r
	}
	ping = time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SonarQube kimliği reddedildi (HTTP %d): sağlık ucu sistem parolası ya da sistem yöneticisi belirteci ister", code)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("SonarQube sağlık bilgisi alınamadı (HTTP %d)", code)}
	}
	var h sonarHealth
	if err := json.Unmarshal(body, &h); err != nil {
		return Result{Up: false, PingMs: ping, Message: "SonarQube sağlık yanıtı okunamadı"}
	}
	return sonarHealthVerdict(c, st.Version, h, ping)
}
