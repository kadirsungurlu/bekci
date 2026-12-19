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

// ScyllaDB izleyicisi: düğümün REST API'si (api_port, varsayılan 10000;
// api_address varsayılan olarak yalnız 127.0.0.1 dinler). Okunanlar:
// /storage_service/operation_mode (NORMAL dışı: STARTING, JOINING,
// LEAVING, DECOMMISSIONED, DRAINING, DRAINED down), /gossiper/endpoint/down/
// (düğümün gözüyle kapalı eşler) ve /gossiper/endpoint/live/ (canlı eşler,
// düğümün kendisi dahil). REST API'nin kimlik doğrulaması yoktur; önünde
// Basic kimlik isteyen vekil varsa kullanıcı adı ve parola girilir.

type ScyllaConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:10000
	MaxDown   int    `json:"max_down,omitempty"`
	MinLive   int    `json:"min_live,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type scyllaChecker struct{}

func init() { Register("scylla", scyllaChecker{}) }

func (scyllaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ScyllaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("ScyllaDB REST API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("ScyllaDB REST API adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("ScyllaDB REST API adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("Kapalı düğüm sınırı 0-10000 arasında olmalı")
	}
	if c.MinLive < 0 || c.MinLive > 10000 {
		return nil, invalid("Canlı düğüm sınırı 0-10000 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (scyllaChecker) Target(raw json.RawMessage) string {
	var c ScyllaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type scyllaState struct {
	Mode string
	Down []string
	Live []string
}

func (scyllaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ScyllaConfig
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
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			msg := describeErr(ctx, err)
			if strings.Contains(err.Error(), "malformed HTTP response") {
				msg = "Yanıt HTTP değil: adres CQL portu (9042) olabilir, REST API api_port (10000) olmalı"
			}
			r := down(msg)
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ScyllaDB yetki reddi (HTTP %d): vekilin kullanıcı adı ve parolasını denetleyin", resp.StatusCode)}
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, out) != nil {
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt ScyllaDB REST API'si gibi görünmüyor (HTTP %d): adres api_port (10000) olmalı, CQL 9042 değil", resp.StatusCode)}
		}
		return nil
	}
	var s scyllaState
	if r := get("/storage_service/operation_mode", &s.Mode); r != nil {
		return *r
	}
	if r := get("/gossiper/endpoint/down/", &s.Down); r != nil {
		return *r
	}
	if r := get("/gossiper/endpoint/live/", &s.Live); r != nil {
		return *r
	}
	return scyllaVerdict(c, s, time.Since(start).Milliseconds())
}

// scyllaVerdict düğüm ve küme durumunu değerlendirir (saf).
func scyllaVerdict(c ScyllaConfig, s scyllaState, ping int64) Result {
	var bad []string
	mode := strings.ToUpper(strings.TrimSpace(s.Mode))
	if mode != "NORMAL" {
		bad = append(bad, fmt.Sprintf("düğüm kipi %s (NORMAL değil)", mode))
	}
	if len(s.Down) > c.MaxDown {
		list := s.Down
		more := ""
		if len(list) > 5 {
			list, more = list[:5], fmt.Sprintf(" +%d", len(s.Down)-5)
		}
		bad = append(bad, fmt.Sprintf("%d kapalı düğüm (sınır %d): %s", len(s.Down), c.MaxDown, strings.Join(list, ", ")+more))
	}
	if c.MinLive > 0 && len(s.Live) < c.MinLive {
		bad = append(bad, fmt.Sprintf("%d canlı düğüm (en az %d)", len(s.Live), c.MinLive))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "ScyllaDB sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("ScyllaDB sağlıklı: NORMAL, %d canlı düğüm", len(s.Live))
	if len(s.Down) > 0 {
		msg += fmt.Sprintf(", %d kapalı düğüm", len(s.Down))
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
