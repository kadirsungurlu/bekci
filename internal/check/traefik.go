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

// Traefik: mode "api" (varsayılan) GET <adres>/api/overview okur; http/tcp/udp
// yönlendirici, servis ve ara katman hata toplamı max_errors'u aşarsa down
// (count_warnings ile uyarılar da sayılır). Hata varsa sorunlu HTTP
// yönlendirici/servis adları ?status=disabled ile iletiye eklenir. "api_ping"
// ayrıca /ping (OK) ister, "ping" yalnız /ping'e bakar (API kapalı kurulum).

type TraefikConfig struct {
	URL           string `json:"url"` // ör. http://traefik:8080
	Mode          string `json:"mode,omitempty"`
	MaxErrors     int    `json:"max_errors"`
	CountWarnings bool   `json:"count_warnings,omitempty"`
	Username      string `json:"username,omitempty"`
	Password      string `json:"password,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type traefikChecker struct{}

func init() { Register("traefik", traefikChecker{}) }

func (traefikChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TraefikConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	// Tarayıcıdan kopyalanan pano adresi (…/dashboard/#/http/routers) kabul edilir.
	if i := strings.Index(c.URL, "/dashboard/#"); i >= 0 {
		c.URL = c.URL[:i]
	}
	c.URL = strings.TrimSuffix(strings.TrimRight(c.URL, "/"), "/dashboard")
	if c.URL == "" {
		return nil, invalid("Traefik adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Traefik adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(u.Path, "/api") || strings.HasSuffix(u.Path, "/ping") {
		return nil, invalid("Traefik adresi sorgu, kimlik, /api ya da /ping yolu içermemeli")
	}
	c.URL = u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/")
	switch c.Mode {
	case "":
		c.Mode = "api"
	case "api", "api_ping", "ping":
	default:
		return nil, invalid("Traefik denetim kipi geçersiz")
	}
	if c.MaxErrors < 0 || c.MaxErrors > 10000 {
		return nil, invalid("Hata sınırı 0-10000 arasında olmalı")
	}
	if c.Mode == "ping" {
		c.MaxErrors, c.CountWarnings = 0, false
	}
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (traefikChecker) Target(raw json.RawMessage) string {
	var c TraefikConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type traefikCount struct {
	Total    int `json:"total"`
	Warnings int `json:"warnings"`
	Errors   int `json:"errors"`
}

type traefikSection struct {
	Routers     *traefikCount `json:"routers"`
	Services    *traefikCount `json:"services"`
	Middlewares *traefikCount `json:"middlewares"`
}

type traefikOverview struct {
	HTTP *traefikSection `json:"http"`
	TCP  *traefikSection `json:"tcp"`
	UDP  *traefikSection `json:"udp"`
}

type traefikItem struct {
	Name   string   `json:"name"`
	Status string   `json:"status"`
	Error  []string `json:"error"`
}

func (traefikChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TraefikConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, b, err
	}
	start := time.Now()
	if c.Mode == "ping" || c.Mode == "api_ping" {
		code, b, err := get("/ping", 4096)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		ping := time.Since(start).Milliseconds()
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Traefik kimliği reddetti (HTTP %d)", code)}
		}
		if code != http.StatusOK || strings.TrimSpace(string(b)) != "OK" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Traefik /ping yanıtı OK değil (HTTP %d)", code)}
		}
		if c.Mode == "ping" {
			return Result{Up: true, PingMs: ping, Message: "ping OK"}
		}
	}
	code, b, err := get("/api/overview", 1<<20)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Traefik kimliği reddetti (HTTP %d)", code)}
	}
	var ov traefikOverview
	if code != http.StatusOK || json.Unmarshal(b, &ov) != nil || (ov.HTTP == nil && ov.TCP == nil && ov.UDP == nil) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Traefik /api/overview ucu gibi görünmüyor (HTTP %d); API etkin mi?", code)}
	}
	var names []string
	firstErr := ""
	if e, _ := traefikProblems(ov, c.CountWarnings); e > c.MaxErrors {
		for _, kind := range []string{"routers", "services"} {
			if !traefikHasErr(ov.HTTP, kind) {
				continue
			}
			code, b, err := get("/api/http/"+kind+"?status=disabled&per_page=20", 1<<20)
			if err != nil || code != http.StatusOK {
				continue
			}
			var items []traefikItem
			if json.Unmarshal(b, &items) == nil {
				for _, it := range items {
					names = append(names, it.Name)
					if firstErr == "" && len(it.Error) > 0 {
						firstErr = it.Error[0]
					}
				}
			}
		}
	}
	return traefikVerdict(c, ov, names, firstErr, ping)
}

func traefikHasErr(s *traefikSection, kind string) bool {
	if s == nil {
		return false
	}
	var n *traefikCount
	switch kind {
	case "routers":
		n = s.Routers
	case "services":
		n = s.Services
	}
	return n != nil && n.Errors > 0
}

// traefikProblems hata (ve istenirse uyarı) toplamını ve hangi bölümlerden
// geldiğini döndürür (ör. "http yönlendirici 2").
func traefikProblems(ov traefikOverview, warnings bool) (int, []string) {
	total := 0
	var parts []string
	sec := []struct {
		name string
		s    *traefikSection
	}{{"http", ov.HTTP}, {"tcp", ov.TCP}, {"udp", ov.UDP}}
	for _, x := range sec {
		if x.s == nil {
			continue
		}
		for _, k := range []struct {
			name string
			n    *traefikCount
		}{{"router", x.s.Routers}, {"service", x.s.Services}, {"middleware", x.s.Middlewares}} {
			if k.n == nil {
				continue
			}
			n := k.n.Errors
			if warnings {
				n += k.n.Warnings
			}
			if n > 0 {
				total += n
				parts = append(parts, fmt.Sprintf("%s %s %d", x.name, k.name, n))
			}
		}
	}
	return total, parts
}

// traefikVerdict özet yanıtını yapılandırmaya göre değerlendirir (saf).
func traefikVerdict(c TraefikConfig, ov traefikOverview, names []string, firstErr string, ping int64) Result {
	errs, parts := traefikProblems(ov, false)
	probs, pparts := traefikProblems(ov, c.CountWarnings)
	routers, services := 0, 0
	for _, s := range []*traefikSection{ov.HTTP, ov.TCP, ov.UDP} {
		if s == nil {
			continue
		}
		if s.Routers != nil {
			routers += s.Routers.Total
		}
		if s.Services != nil {
			services += s.Services.Total
		}
	}
	if probs > c.MaxErrors {
		msg := fmt.Sprintf("Traefik'te %d hata (sınır %d): %s", probs, c.MaxErrors, strings.Join(pparts, ", "))
		if c.CountWarnings {
			msg = fmt.Sprintf("Traefik'te %d hata/uyarı (sınır %d): %s", probs, c.MaxErrors, strings.Join(pparts, ", "))
		}
		if len(names) > 0 {
			msg += "; " + fmt.Sprintf("devre dışı: %s", patroniList(names))
		}
		if firstErr != "" {
			if len(firstErr) > 160 {
				firstErr = firstErr[:160] + "..."
			}
			msg += "; " + fmt.Sprintf("hata: %s", firstErr)
		}
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	msg := fmt.Sprintf("%d yönlendirici, %d servis", routers, services)
	if errs > 0 {
		msg += "; " + fmt.Sprintf("hata: %s", strings.Join(parts, ", "))
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
