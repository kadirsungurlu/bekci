package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Gitea / Forgejo. Kimliksiz GET /api/healthz (RFC taslağı health+json):
// {"status":"pass","description":"Gitea: ...","checks":{"cache:ping":[{"status":"pass",...}],
// "database:ping":[{"status":"pass",...}]}}. Veritabanı ya da önbellek düşerse status "fail"
// ve HTTP 500 döner. fail çalışmıyor sayılır; warn iletiye yazılır, warn_down açıksa çalışmıyor.
// Sağlıklıyken GET /api/v1/version sürümü iletiye eklenir (REQUIRE_SIGNIN_VIEW ile kapalıysa atlanır).
// Alt yolda yayınlanıyorsa yol adrese yazılır. Yönlendirme izlenmez.

type GiteaConfig struct {
	URL       string `json:"url"` // ör. https://git.ornek.com
	WarnDown  bool   `json:"warn_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type giteaChecker struct{}

func init() { Register("gitea", giteaChecker{}) }

func (giteaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GiteaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Gitea/Forgejo adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Gitea/Forgejo adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (giteaChecker) Target(raw json.RawMessage) string {
	var c GiteaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (giteaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GiteaConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/api/healthz")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("Gitea/Forgejo sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Gitea/Forgejo yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	type item struct {
		Status string `json:"status"`
		Output string `json:"output"`
	}
	var st struct {
		Status *string           `json:"status"`
		Checks map[string][]item `json:"checks"`
	}
	if json.Unmarshal(body, &st) != nil || st.Status == nil {
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Gitea/Forgejo yanıtı HTTP %d", code))
		}
		return fail("Gitea/Forgejo sağlık yanıtı okunamadı: adres Gitea ya da Forgejo değil olabilir")
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	names := make([]string, 0, len(st.Checks))
	for k := range st.Checks {
		names = append(names, k)
	}
	sort.Strings(names)
	var fails, warns []string
	for _, n := range names {
		worst := ""
		out := ""
		for _, it := range st.Checks[n] {
			s := strings.ToLower(strings.TrimSpace(it.Status))
			switch {
			case s == "fail" || (s != "pass" && s != "ok" && s != "warn" && s != ""):
				if worst != "fail" {
					worst, out = "fail", it.Output
				}
			case s == "warn" && worst == "":
				worst, out = "warn", it.Output
			}
		}
		label := clip(n, 40)
		if o := clip(out, 80); o != "" {
			label += " (" + o + ")"
		}
		switch worst {
		case "fail":
			fails = append(fails, label)
		case "warn":
			warns = append(warns, label)
		}
	}
	top := strings.ToLower(strings.TrimSpace(*st.Status))
	switch {
	case top == "fail" || len(fails) > 0 || (top != "pass" && top != "warn"):
		if len(fails) == 0 {
			return fail(fmt.Sprintf("Gitea/Forgejo sağlıksız (HTTP %d): durum %s", code, clip(*st.Status, 20)))
		}
		return fail(fmt.Sprintf("Gitea/Forgejo sağlıksız (HTTP %d): %s", code, strings.Join(fails, "; ")))
	case (top == "warn" || len(warns) > 0) && c.WarnDown:
		if len(warns) == 0 {
			return fail(fmt.Sprintf("Gitea/Forgejo uyarı veriyor (HTTP %d)", code))
		}
		return fail(fmt.Sprintf("Gitea/Forgejo uyarı veriyor (HTTP %d): %s", code, strings.Join(warns, "; ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Gitea/Forgejo yanıtı HTTP %d", code))
	}
	ver := ""
	if vc, vb, err := get("/api/v1/version"); err == nil && vc == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(vb, &v) == nil {
			ver = clip(v.Version, 40)
		}
	}
	w := strings.Join(warns, "; ")
	switch {
	case ver != "" && w != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gitea/Forgejo %s sağlıklı, uyarı: %s", ver, w)}
	case w != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gitea/Forgejo sağlıklı, uyarı: %s", w)}
	case ver != "" && top == "warn":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gitea/Forgejo %s sağlıklı, uyarı var", ver)}
	case top == "warn":
		return Result{Up: true, PingMs: ping, Message: "Gitea/Forgejo sağlıklı, uyarı var"}
	case ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gitea/Forgejo %s sağlıklı", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: "Gitea/Forgejo sağlıklı"}
}
