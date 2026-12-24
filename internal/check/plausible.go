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

// Plausible CE (web analitiği). Kimliksiz GET /api/health:
// {"postgres":"ok","clickhouse":"ok","sites_cache":"ok"}; biri "ok" değilse Plausible
// HTTP 500 döner. Düşen bileşenler (değeriyle) iletiye yazılır. Alt yolda yayınlanıyorsa
// yol adrese yazılır. Yönlendirme izlenmez.

type PlausibleConfig struct {
	URL       string `json:"url"` // ör. https://plausible.ornek.com
	IgnoreTLS bool   `json:"ignore_tls"`
}

type plausibleChecker struct{}

func init() { Register("plausible", plausibleChecker{}) }

func (plausibleChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PlausibleConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = plausiblePano(c.URL)
	if c.URL == "" {
		return nil, invalid("Plausible adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Plausible adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (plausibleChecker) Target(raw json.RawMessage) string {
	var c PlausibleConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// plausiblePano tarayıcıdan kopyalanan pano adresini köke indirir: /sites, /settings,
// /share/<alan>?auth=..., /<alan>?period=day. Site adı noktalı olduğundan noktalı ilk
// bölümün önünde kesilir; alt yol (vekil arkasında /plausible) korunur.
func plausiblePano(raw string) string {
	s := panoKoku(raw, "sites", "settings", "login", "register", "share", "api", "stats", "billing")
	if u, err := url.Parse(s); err == nil && u.Host != "" {
		head, _, _ := strings.Cut(s, "?")
		base := strings.TrimSuffix(head, u.EscapedPath())
		parts := strings.Split(u.EscapedPath(), "/")
		for i, p := range parts {
			if strings.Contains(p, ".") {
				return strings.TrimRight(base+strings.Join(parts[:i], "/"), "/")
			}
		}
	}
	return s
}

// plausibleParts sabit sırada denetlenen bileşenler (sessions 3.x ile geldi, eskide yok).
var plausibleParts = []string{"postgres", "clickhouse", "sites_cache", "sessions"}

func (plausibleChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PlausibleConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/health", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	switch {
	case code == http.StatusNotFound:
		return fail("Plausible sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Plausible yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	var st map[string]json.RawMessage
	if json.Unmarshal(body, &st) != nil || st == nil {
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Plausible yanıtı HTTP %d", code))
		}
		return fail("Plausible sağlık yanıtı okunamadı: adres Plausible değil olabilir")
	}
	var bad, nulls []string
	seen := 0
	for _, k := range plausibleParts {
		v, ok := st[k]
		if !ok {
			continue
		}
		seen++
		var sv string
		if json.Unmarshal(v, &sv) != nil {
			sv = strings.TrimSpace(string(v))
		}
		if strings.TrimSpace(string(v)) == "null" {
			// PostgreSQL düşünce sites_cache denetlenemez, null gelir: başka düşen
			// bileşen varsa iletiyi kalabalıklaştırmaz.
			nulls = append(nulls, k+": null")
			continue
		}
		if !strings.EqualFold(strings.TrimSpace(sv), "ok") {
			if len(sv) > 80 {
				sv = sv[:80] + "..."
			}
			bad = append(bad, k+": "+sv)
		}
	}
	if len(bad) == 0 {
		bad = nulls
	}
	switch {
	case seen == 0:
		return fail("Plausible sağlık yanıtı okunamadı: adres Plausible değil olabilir")
	case len(bad) > 0:
		return fail(fmt.Sprintf("Plausible sağlıksız (HTTP %d): %s", code, strings.Join(bad, "; ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Plausible yanıtı HTTP %d", code))
	}
	if _, has := st["sessions"]; has {
		return Result{Up: true, PingMs: ping, Message: "Plausible sağlıklı (PostgreSQL, ClickHouse, site önbelleği, oturumlar)"}
	}
	return Result{Up: true, PingMs: ping, Message: "Plausible sağlıklı (PostgreSQL, ClickHouse, site önbelleği)"}
}
