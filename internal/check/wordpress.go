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

// WordPress izleyicisi. GET <site>/wp-json/ (404'te ?rest_route=/) REST
// kökünden site adı okunur; yanıt yoksa ya da WordPress değilse down.
// Kullanıcı + uygulama parolası verilmişse Site Health REST uçları
// (wp-site-health/v1/tests/<test>) Basic kimlikle okunur: status "critical"
// olan test varsa down, "recommended" olanlar iletide. Bu WordPress sürümünde
// olmayan test (404) atlanır. Yalnız okunur; yönlendirme izlenmez.

type WordPressConfig struct {
	URL       string `json:"url"`
	User      string `json:"user"`
	Password  string `json:"password"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

// wordPressTests yönetici yetkisiyle okunabilen, eşzamansız Site Health
// testleri (WordPress 5.6+; page-cache 6.1+).
var wordPressTests = []string{"background-updates", "loopback-requests", "https-status", "dotorg-communication", "authorization-header", "page-cache"}

type wordPressChecker struct{}

func init() { Register("wordpress", wordPressChecker{}) }

func (wordPressChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WordPressConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("WordPress site adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("WordPress site adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	p := strings.TrimRight(u.Path, "/")
	p = strings.TrimSuffix(p, "/wp-json")
	u.Path, u.RawPath = p, ""
	c.URL = u.String()
	c.User = strings.TrimSpace(c.User)
	if len(c.User) > 200 || len(c.Password) > 200 {
		return nil, invalid("WordPress kullanıcı adı ve uygulama parolası en çok 200 karakter olmalı")
	}
	if (c.User == "") != (c.Password == "") {
		return nil, invalid("WordPress kullanıcı adı ve uygulama parolası birlikte girilmeli")
	}
	return encode(c), nil
}

func (wordPressChecker) Target(raw json.RawMessage) string {
	var c WordPressConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type wordPressTest struct {
	Test   string `json:"test"`
	Label  string `json:"label"`
	Status string `json:"status"`
}

// wordPressVerdict Site Health sonuçlarını değerlendirir (saf).
func wordPressVerdict(name string, tests []wordPressTest) (bool, string) {
	site := ""
	if name != "" {
		site = fmt.Sprintf(" (%s)", truncate(name, 60))
	}
	var crit, rec []string
	for _, t := range tests {
		l := truncate(strings.TrimSpace(t.Label), 80)
		if l == "" {
			l = t.Test
		}
		switch t.Status {
		case "critical":
			crit = append(crit, l)
		case "recommended":
			rec = append(rec, l)
		}
	}
	if len(tests) == 0 {
		return true, fmt.Sprintf("WordPress yanıt veriyor%s", site)
	}
	first := func(s []string) string {
		if len(s) > 3 {
			return strings.Join(s[:3], "; ") + "; ..."
		}
		return strings.Join(s, "; ")
	}
	if len(crit) > 0 {
		return false, fmt.Sprintf("WordPress site sağlığı: %d kritik sorun: %s%s", len(crit), first(crit), site)
	}
	if len(rec) > 0 {
		return true, fmt.Sprintf("WordPress site sağlığı: %d test geçti, %d öneri: %s%s", len(tests)-len(rec), len(rec), first(rec), site)
	}
	return true, fmt.Sprintf("WordPress site sağlığı: %d test geçti%s", len(tests), site)
}

func wordPressStatus(code int, loc string, auth bool) string {
	switch {
	case code == http.StatusUnauthorized && auth:
		return "WordPress kullanıcı adını ya da uygulama parolasını reddetti (HTTP 401)"
	case code == http.StatusForbidden && auth:
		return "WordPress kullanıcısının site sağlığını görme yetkisi yok (HTTP 403): yönetici hesabı gerekir"
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("WordPress REST API erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "WordPress REST API bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("WordPress yönlendirdi (HTTP %d -> %s): adresi buna göre girin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("WordPress yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("WordPress yanıtı HTTP %d", code)
}

func (wordPressChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WordPressConfig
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
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	const unreadable = "WordPress REST yanıtı okunamadı: adres bir WordPress sitesi değil olabilir"
	plain := false // kalıcı bağlantı kapalı sitelerde ?rest_route= biçimi
	ep := func(route string) string {
		if plain {
			return c.URL + "/?rest_route=" + url.QueryEscape(route)
		}
		return c.URL + "/wp-json" + route
	}
	// get: kod 200 ise gövdeyi out'a çözer; dönen kod çağırana kalır.
	get := func(route string, auth bool, out any) (int, string, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep(route), nil)
		if err != nil {
			return 0, "", err
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.SetBasicAuth(c.User, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", err
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode == http.StatusOK && json.Unmarshal(b, out) != nil {
			return -1, "", nil
		}
		return resp.StatusCode, resp.Header.Get("Location"), nil
	}
	var root struct {
		Name       string   `json:"name"`
		Namespaces []string `json:"namespaces"`
	}
	code, loc, err := get("/", false, &root)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code == http.StatusNotFound {
		plain = true
		if code, loc, err = get("/", false, &root); err != nil {
			return fail(describeErr(ctx, err))
		}
	}
	if code == -1 || (code == http.StatusOK && root.Namespaces == nil) {
		return fail(unreadable)
	}
	if code != http.StatusOK {
		return fail(wordPressStatus(code, loc, false))
	}
	name := strings.TrimSpace(root.Name)
	if c.User == "" {
		up, msg := wordPressVerdict(name, nil)
		r := fail(msg)
		r.Up = up
		return r
	}
	has := false
	for _, n := range root.Namespaces {
		if n == "wp-site-health/v1" {
			has = true
		}
	}
	if !has {
		return fail("WordPress site sağlığı REST API'si yok: WordPress 5.6 ya da üstü gerekir")
	}
	var tests []wordPressTest
	for _, t := range wordPressTests {
		var tr wordPressTest
		code, loc, err := get("/wp-site-health/v1/tests/"+t, true, &tr)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		switch {
		case code == http.StatusNotFound:
			continue // bu sürümde yok
		case code == -1:
			return fail(unreadable)
		case code != http.StatusOK:
			return fail(wordPressStatus(code, loc, true))
		}
		if tr.Test == "" {
			tr.Test = t
		}
		tests = append(tests, tr)
	}
	up, msg := wordPressVerdict(name, tests)
	r := fail(msg)
	r.Up = up
	return r
}
