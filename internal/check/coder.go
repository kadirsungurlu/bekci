package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Coder (uzak geliştirme ortamları) izleyicisi. GET /api/v2/debug/health
// "Coder-Session-Token" başlığıyla okunur (Owner rolü gerekir). Bölümlerden
// (access_url, database, pubsub, derp, websocket, workspace_proxy,
// provisioner_daemons ve sonradan eklenenler: severity/healthy taşıyan her nesne)
// severity error olan ya da healthy false olan down; warning bölümleri iletide,
// warn_down ile down. ignore_sections virgülle bölüm adlarını yok sayar;
// dismissed (panelde susturulmuş) bölümler sayılmaz. Bölüm yoksa üst düzey
// healthy/severity kullanılır. Coder raporu 10 dakika önbellekte tuttuğundan
// ?force=true ile taze rapor istenir. Yönlendirme izlenmez.

type CoderConfig struct {
	URL            string `json:"url"`
	Token          string `json:"token,omitempty"`
	IgnoreSections string `json:"ignore_sections,omitempty"`
	WarnDown       bool   `json:"warn_down"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type coderChecker struct{}

func init() { Register("coder", coderChecker{}) }

var coderSections = []string{"access_url", "database", "pubsub", "derp", "websocket", "workspace_proxy", "provisioner_daemons"}

func (coderChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CoderConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "workspaces", "templates", "deployment", "health", "settings", "login", "api")
	if c.URL == "" {
		return nil, invalid("Coder adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Coder adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Coder oturum belirteci gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Coder oturum belirteci geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.IgnoreSections, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p == "" {
			continue
		}
		known := false
		for _, s := range coderSections {
			if s == p {
				known = true
				break
			}
		}
		if !known {
			return nil, invalid("Bilinmeyen Coder bölümü: %s", truncate(p, 40))
		}
		parts = append(parts, p)
	}
	c.IgnoreSections = strings.Join(parts, ",")
	return encode(c), nil
}

func (coderChecker) Target(raw json.RawMessage) string {
	var c CoderConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type coderSection struct {
	Healthy   *bool             `json:"healthy"`
	Severity  string            `json:"severity"`
	Dismissed bool              `json:"dismissed"`
	Error     *string           `json:"error"`
	Warnings  []json.RawMessage `json:"warnings"`
}

// coderNote bölümün ilk açıklamasını döner: hata, yoksa ilk uyarı (dize ya da {code,message}).
func coderNote(s coderSection) string {
	if s.Error != nil && strings.TrimSpace(*s.Error) != "" {
		return truncate(strings.TrimSpace(*s.Error), 120)
	}
	for _, w := range s.Warnings {
		var str string
		if json.Unmarshal(w, &str) == nil && str != "" {
			return truncate(str, 120)
		}
		var o struct {
			Code    string `json:"code"`
			Message string `json:"message"`
		}
		if json.Unmarshal(w, &o) == nil && (o.Message != "" || o.Code != "") {
			if o.Message == "" {
				return o.Code
			}
			return truncate(o.Message, 120)
		}
	}
	return ""
}

// coderSectionNames yanıttaki anahtarları döner: önce bilinen bölümler sırasıyla,
// sonra bilinmeyenler ada göre (yeni Coder sürümünün eklediği bölüm atlanmasın).
func coderSectionNames(all map[string]json.RawMessage) []string {
	var names, extra []string
	for _, n := range coderSections {
		if _, ok := all[n]; ok {
			names = append(names, n)
		}
	}
	for n := range all {
		if !slices.Contains(coderSections, n) {
			extra = append(extra, n)
		}
	}
	sort.Strings(extra)
	return append(names, extra...)
}

// coderVerdict yanıtı değerlendirir (saf).
func coderVerdict(c CoderConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized:
		return false, "Coder oturum belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return false, "Coder sağlık raporu için Owner rolü gerekli (HTTP 403)"
	case code == http.StatusNotFound:
		return false, "Coder sağlık ucu bulunamadı (HTTP 404): adresi ve sürümü denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Coder yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		// Veritabanı kopunca 500 + {"message":...,"detail":...} gelir.
		var e struct {
			Detail string `json:"detail"`
		}
		if json.Unmarshal(body, &e) == nil && strings.TrimSpace(e.Detail) != "" {
			return false, fmt.Sprintf("Coder yanıtı HTTP %d: %s", code, truncate(strings.TrimSpace(e.Detail), 120))
		}
		return false, fmt.Sprintf("Coder yanıtı HTTP %d", code)
	}
	var all map[string]json.RawMessage
	if err := json.Unmarshal(body, &all); err != nil || all == nil {
		return false, "Coder yanıtı okunamadı: adres Coder değil olabilir"
	}
	var top struct {
		Healthy  *bool  `json:"healthy"`
		Severity string `json:"severity"`
		Version  string `json:"coder_version"`
	}
	json.Unmarshal(body, &top)
	if top.Healthy == nil && top.Severity == "" {
		return false, "Coder yanıtı okunamadı: adres Coder değil olabilir"
	}
	ignored := map[string]bool{}
	for _, p := range strings.Split(c.IgnoreSections, ",") {
		if p != "" {
			ignored[p] = true
		}
	}
	var errs, warns []string
	seen := 0
	for _, n := range coderSectionNames(all) {
		raw := all[n]
		var s coderSection
		if json.Unmarshal(raw, &s) != nil || (s.Healthy == nil && s.Severity == "") {
			continue
		}
		seen++
		if ignored[n] || s.Dismissed {
			continue
		}
		item := n
		if note := coderNote(s); note != "" {
			item += ": " + note
		}
		switch {
		case s.Severity == "error" || (s.Healthy != nil && !*s.Healthy):
			errs = append(errs, item)
		case s.Severity == "warning":
			warns = append(warns, item)
		}
	}
	if seen == 0 {
		switch {
		case top.Severity == "error" || (top.Healthy != nil && !*top.Healthy):
			errs = append(errs, "severity "+top.Severity)
		case top.Severity == "warning":
			warns = append(warns, "severity warning")
		}
	}
	ver := ""
	if v := strings.TrimSpace(top.Version); v != "" {
		ver = " (" + truncate(v, 40) + ")"
	}
	if len(errs) > 0 {
		if len(warns) > 0 {
			return false, fmt.Sprintf("Coder sağlıksız, uyarılar da var: %s; uyarı: %s", strings.Join(errs, "; "), strings.Join(warns, "; "))
		}
		return false, fmt.Sprintf("Coder sağlıksız: %s", strings.Join(errs, "; "))
	}
	if len(warns) > 0 {
		if c.WarnDown {
			return false, fmt.Sprintf("Coder uyarı veriyor: %s", strings.Join(warns, "; "))
		}
		return true, fmt.Sprintf("Coder çalışıyor%s, uyarı: %s", ver, strings.Join(warns, "; "))
	}
	return true, fmt.Sprintf("Coder sağlıklı%s", ver)
}

func (coderChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CoderConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v2/debug/health?force=true", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Coder-Session-Token", c.Token)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := coderVerdict(c, resp.StatusCode, body)
	return Result{Up: up, PingMs: ping, Message: msg}
}
