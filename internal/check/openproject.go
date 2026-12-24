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

// OpenProject (proje yönetimi). GET /health_checks/all.json (okcomputer):
// {"default":{"message":"...","success":true},"database":{...},"worker":{...},
// "worker_backed_up":{...},"mail":{...},"puma":{...}}; bir denetim düşerse HTTP 500.
// success false denetim çalışmıyor sayılır (ad + ileti iletide). OpenProject'in isteğe
// bağlı saydığı worker_backed_up (iş kuyruğu birikmesi) ve puma (istek birikmesi)
// uyarıdır: çalışıyor sayılır, warn_down açıksa çalışmıyor.
// OPENPROJECT_HEALTH__CHECKS__AUTHENTICATION__PASSWORD ayarlıysa Basic kimlik verilir;
// kullanıcı adı OpenProject'te sabittir (health_checks), boşsa o kullanılır.
// Yönlendirme izlenmez.

type OpenProjectConfig struct {
	URL       string `json:"url"` // ör. https://openproject.ornek.com
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	WarnDown  bool   `json:"warn_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type openprojectChecker struct{}

const openprojectUser = "health_checks"

// openprojectKok kopyalanan sayfa adresini köke indirir. Yalnız "/projects" ile biten
// adres kesilmez: alt yolun kendisi olabilir.
func openprojectKok(raw string) string {
	s := panoKoku(raw, "work_packages", "health_checks", "health_check", "login", "my", "admin", "api",
		"notifications", "news", "activity", "users", "meetings", "boards", "calendars", "team_planners")
	if strings.HasSuffix(s, "/projects") {
		return s
	}
	return panoKoku(s, "projects")
}

// openprojectErr istek hatasını açıklar: veritabanı yanıt vermezken sağlık ucu bekler.
func openprojectErr(ctx context.Context, err error) string {
	if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
		return "Sunucu HTTPS değil düz HTTP yanıt verdi; adresi http:// ile girin"
	}
	if ctx.Err() != nil {
		return "OpenProject sağlık ucu yanıt vermedi (zaman aşımı); veritabanı yanıt vermiyor olabilir"
	}
	return describeErr(ctx, err)
}

func init() { Register("openproject", openprojectChecker{}) }

func (openprojectChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OpenProjectConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = openprojectKok(c.URL)
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("OpenProject adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("OpenProject adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.ContainsAny(c.Username, ": \t") || len(c.Username) > 256 {
		return nil, invalid("OpenProject kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.Username == "" && c.Password != "" {
		c.Username = openprojectUser
	}
	return encode(c), nil
}

func (openprojectChecker) Target(raw json.RawMessage) string {
	var c OpenProjectConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type opCheck struct {
	Message string `json:"message"`
	Success *bool  `json:"success"`
}

func (openprojectChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OpenProjectConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/health_checks/all.json", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(openprojectErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("OpenProject sağlık denetimi kimlik reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
	case code == http.StatusNotFound:
		return fail("OpenProject sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("OpenProject yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	var all map[string]json.RawMessage
	if json.Unmarshal(body, &all) != nil || all == nil {
		if code == http.StatusInternalServerError {
			return fail("OpenProject yanıtı HTTP 500: veritabanına ulaşamıyor olabilir")
		}
		if code != http.StatusOK {
			return fail(fmt.Sprintf("OpenProject yanıtı HTTP %d", code))
		}
		return fail("OpenProject sağlık yanıtı okunamadı: adres OpenProject değil olabilir")
	}
	names := make([]string, 0, len(all))
	for k := range all {
		names = append(names, k)
	}
	sort.Strings(names)
	var bad, warns []string
	seen := 0
	for _, k := range names {
		var ch opCheck
		if json.Unmarshal(all[k], &ch) != nil || ch.Success == nil {
			continue
		}
		seen++
		if *ch.Success {
			continue
		}
		msg := truncate(strings.TrimSpace(ch.Message), 160)
		item := k
		if msg != "" {
			item += ": " + msg
		}
		if k == "worker_backed_up" || k == "puma" {
			warns = append(warns, item)
		} else {
			bad = append(bad, item)
		}
	}
	switch {
	case seen == 0:
		if code != http.StatusOK {
			return fail(fmt.Sprintf("OpenProject yanıtı HTTP %d", code))
		}
		return fail("OpenProject sağlık yanıtı okunamadı: adres OpenProject değil olabilir")
	case len(bad) > 0:
		if len(bad) > 5 {
			bad = append(bad[:5], fmt.Sprintf("+%d", len(bad)-5))
		}
		return fail(fmt.Sprintf("OpenProject sağlıksız: %s", strings.Join(bad, "; ")))
	case len(warns) > 0:
		return Result{Up: !c.WarnDown, PingMs: ping, Message: fmt.Sprintf("OpenProject çalışıyor, uyarı: %s", strings.Join(warns, "; "))}
	case code != http.StatusOK:
		return fail(fmt.Sprintf("OpenProject yanıtı HTTP %d", code))
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("OpenProject sağlıklı (%d denetim)", seen)}
}
