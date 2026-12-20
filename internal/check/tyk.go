package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Tyk Gateway izleyicisi (varsayılan 8080). GET /hello (gateway ayarı
// health_check_endpoint_name ile değişebilir; path alanı) kimliksiz sağlık
// yanıtı verir: {"status":"pass|warn|fail","version":..,"details":{"redis":
// {"status":..},"dashboard":{..},"rpc":{..}}}. Tyk fail durumunda 503 döner.
// status fail ya da bir bileşen fail ise down; warn varsayılan olarak up
// (iletide bileşen adı), warn_down açıksa down.

type TykConfig struct {
	URL       string `json:"url"`            // ör. http://10.0.0.5:8080
	Path      string `json:"path,omitempty"` // varsayılan /hello
	WarnDown  bool   `json:"warn_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type tykChecker struct{}

func init() { Register("tyk", tykChecker{}) }

var tykPathRe = regexp.MustCompile(`^/[A-Za-z0-9._~\-/]{0,200}$`)

func (tykChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TykConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Tyk adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Tyk adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Path = strings.TrimSpace(c.Path)
	if c.Path == "/hello" {
		c.Path = ""
	}
	if c.Path != "" {
		if !strings.HasPrefix(c.Path, "/") {
			c.Path = "/" + c.Path
		}
		if !tykPathRe.MatchString(c.Path) || strings.Contains(c.Path, "..") {
			return nil, invalid("Tyk sağlık yolu geçersiz: %s", truncate(c.Path, 60))
		}
	}
	return encode(c), nil
}

func (tykChecker) Target(raw json.RawMessage) string {
	var c TykConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type tykHealth struct {
	Status  string `json:"status"`
	Version string `json:"version"`
	Details map[string]struct {
		Status string `json:"status"`
		Output string `json:"output"`
	} `json:"details"`
}

func (tykChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TykConfig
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
	path := c.Path
	if path == "" {
		path = "/hello"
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
	body, rerr := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	resp.Body.Close()
	ping := time.Since(start).Milliseconds()
	code := resp.StatusCode
	var h tykHealth
	parsed := rerr == nil && json.Unmarshal(body, &h) == nil && h.Status != ""
	if !parsed {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk kimlik reddedildi (HTTP %d)", code)}
		case code == http.StatusNotFound:
			return Result{Up: false, PingMs: ping, Message: "Tyk sağlık ucu bulunamadı (HTTP 404): adresi ve yolu denetleyin"}
		case code >= 300 && code < 400:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk yönlendirdi (HTTP %d): adresi denetleyin", code)}
		case code != http.StatusOK:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk yanıtı HTTP %d", code)}
		}
		return Result{Up: false, PingMs: ping, Message: "Tyk sağlık yanıtı okunamadı"}
	}
	var fails, warns []string
	names := make([]string, 0, len(h.Details))
	for n := range h.Details {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		d := h.Details[n]
		label := truncate(n, 40)
		if o := strings.TrimSpace(d.Output); o != "" {
			label += ": " + truncate(o, 80)
		}
		switch strings.ToLower(d.Status) {
		case "fail":
			fails = append(fails, label)
		case "warn":
			warns = append(warns, label)
		}
	}
	st := strings.ToLower(strings.TrimSpace(h.Status))
	switch {
	case st == "fail" || len(fails) > 0:
		if len(fails) > 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk sağlıksız: %s", strings.Join(fails, ", "))}
		}
		return Result{Up: false, PingMs: ping, Message: "Tyk sağlıksız"}
	case st == "warn" || len(warns) > 0:
		w := strings.Join(warns, ", ")
		if w == "" {
			w = "-"
		}
		if c.WarnDown {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk uyarıda: %s", w)}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Tyk çalışıyor, uyarı: %s", w)}
	case st != "pass":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk durumu bilinmiyor: %s", truncate(st, 40))}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tyk yanıtı HTTP %d", code)}
	}
	if v := truncate(strings.TrimSpace(h.Version), 40); v != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Tyk sağlıklı (sürüm %s)", v)}
	}
	return Result{Up: true, PingMs: ping, Message: "Tyk sağlıklı"}
}
