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
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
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

// plausibleParts sabit sırada denetlenen bileşenler.
var plausibleParts = []string{"postgres", "clickhouse", "sites_cache"}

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
	var bad []string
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
		if !strings.EqualFold(strings.TrimSpace(sv), "ok") {
			if len(sv) > 80 {
				sv = sv[:80] + "..."
			}
			bad = append(bad, k+": "+sv)
		}
	}
	switch {
	case seen == 0:
		return fail("Plausible sağlık yanıtı okunamadı: adres Plausible değil olabilir")
	case len(bad) > 0:
		return fail(fmt.Sprintf("Plausible sağlıksız (HTTP %d): %s", code, strings.Join(bad, "; ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Plausible yanıtı HTTP %d", code))
	}
	return Result{Up: true, PingMs: ping, Message: "Plausible sağlıklı (PostgreSQL, ClickHouse, site önbelleği)"}
}
