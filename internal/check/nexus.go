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

// Sonatype Nexus Repository izleyicisi. Kullanıcı verilmezse kimliksiz
// /service/rest/v1/status okunur (200 hazır, 503 kullanılamıyor). Kullanıcı
// verilirse /service/rest/v1/status/check (nx-metrics-all yetkisi) okunur:
// her sistem denetimi (Blob Stores Ready, Read-Only Detector, File
// Descriptors, Default Admin Credentials ...) için healthy false olan varsa
// çalışmıyor sayılır, iletisi gösterilir; exclude ile denetim yok sayılır.
// check_writable ile /service/rest/v1/status/writable 503 (salt okunur kip)
// de çalışmıyor sayılır.

const (
	nexusStatusPath   = "/service/rest/v1/status"
	nexusCheckPath    = "/service/rest/v1/status/check"
	nexusWritablePath = "/service/rest/v1/status/writable"
)

var nexusNameRe = regexp.MustCompile(`^[\p{L}0-9 _.()/-]{1,60}$`)

type NexusConfig struct {
	URL           string `json:"url"`                // ör. https://nexus.example.com
	Username      string `json:"username,omitempty"` // boş: kimliksiz durum ucu
	Password      string `json:"password,omitempty"`
	Exclude       string `json:"exclude,omitempty"` // virgülle ayrılmış denetim adları
	CheckWritable bool   `json:"check_writable,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type nexusChecker struct{}

func init() { Register("nexus", nexusChecker{}) }

func (nexusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NexusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Nexus adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Nexus adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Nexus adresinde sorgu ya da kimlik olmamalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Geçersiz Nexus kullanıcı adı")
	}
	if c.Username == "" {
		c.Password = ""
		c.Exclude = ""
	}
	exc := caddyList(c.Exclude)
	for _, n := range exc {
		if !nexusNameRe.MatchString(n) {
			return nil, invalid("Geçersiz Nexus denetim adı: %s", n)
		}
	}
	c.Exclude = strings.Join(exc, ",")
	return encode(c), nil
}

func (nexusChecker) Target(raw json.RawMessage) string {
	var c NexusConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type nexusCheck struct {
	Healthy bool   `json:"healthy"`
	Message string `json:"message"`
	Error   any    `json:"error"`
}

func (nexusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NexusConfig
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
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	var res Result
	if c.Username == "" {
		code, _, err := get(nexusStatusPath, false)
		ping := time.Since(start).Milliseconds()
		switch {
		case err != nil:
			return down(describeErr(ctx, err))
		case code == http.StatusServiceUnavailable:
			return Result{Up: false, PingMs: ping, Message: "Nexus kullanılamıyor (HTTP 503)"}
		case code != http.StatusOK:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Nexus durum ucu gibi görünmüyor (HTTP %d)", code)}
		}
		res = Result{Up: true, PingMs: ping, Message: "Nexus hazır"}
	} else {
		code, body, err := get(nexusCheckPath, true)
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return down(describeErr(ctx, err))
		}
		switch code {
		case http.StatusUnauthorized:
			return Result{Up: false, PingMs: ping, Message: "Nexus kimlik doğrulaması başarısız (HTTP 401)"}
		case http.StatusForbidden:
			return Result{Up: false, PingMs: ping, Message: "Nexus kullanıcısının nx-metrics-all yetkisi yok (HTTP 403)"}
		case http.StatusServiceUnavailable:
			return Result{Up: false, PingMs: ping, Message: "Nexus kullanılamıyor (HTTP 503)"}
		}
		var checks map[string]nexusCheck
		if code != http.StatusOK || json.Unmarshal(body, &checks) != nil || len(checks) == 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Nexus durum ucu gibi görünmüyor (HTTP %d)", code)}
		}
		res = nexusVerdict(c, checks, ping)
		if !res.Up {
			return res
		}
	}
	if c.CheckWritable {
		code, _, err := get(nexusWritablePath, false)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		res.PingMs = time.Since(start).Milliseconds()
		switch code {
		case http.StatusOK:
			res.Message += ", yazılabilir"
		case http.StatusServiceUnavailable:
			return Result{Up: false, PingMs: res.PingMs, Message: "Nexus salt okunur kipte (yazma kapalı)"}
		default:
			return Result{Up: false, PingMs: res.PingMs, Message: fmt.Sprintf("Yanıt Nexus durum ucu gibi görünmüyor (HTTP %d)", code)}
		}
	}
	return res
}

// nexusVerdict sistem denetimlerini değerlendirir (saf).
func nexusVerdict(c NexusConfig, checks map[string]nexusCheck, ping int64) Result {
	exc := map[string]bool{}
	for _, n := range caddyList(c.Exclude) {
		exc[strings.ToLower(n)] = true
	}
	names := make([]string, 0, len(checks))
	for n := range checks {
		names = append(names, n)
	}
	sort.Strings(names)
	var bad []string
	n := 0
	for _, name := range names {
		if exc[strings.ToLower(name)] {
			continue
		}
		n++
		ch := checks[name]
		if ch.Healthy {
			continue
		}
		s := name
		if m := strings.TrimSpace(ch.Message); m != "" {
			if len(m) > 160 {
				m = m[:160] + "..."
			}
			s += " (" + m + ")"
		}
		bad = append(bad, s)
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Nexus sağlıksız: " + strings.Join(bad, ", ")}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Nexus sağlıklı: %d denetim", n)}
}
