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

// VictoriaMetrics vmalert izleyicisi. GET /api/v1/rules okunur: health "err"
// olan kural sayısı max_errors'u (varsayılan 0) aşarsa down (ilk hatalar
// iletide). groups süzgeci verilirse yalnız o gruplara bakılır, olmayan grup
// down. max_firing > 0 ise /api/v1/alerts okunur ve (süzgeçteki gruplarda)
// firing uyarı sayısı max_firing'i aşarsa down.

type VmalertConfig struct {
	URL       string `json:"url"`              // ör. http://10.0.0.5:8880
	Groups    string `json:"groups,omitempty"` // virgülle ayrılmış grup adı
	MaxErrors int    `json:"max_errors"`
	MaxFiring int    `json:"max_firing"` // 0 = kapalı
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type vmalertChecker struct{}

func init() { Register("vmalert", vmalertChecker{}) }

func (vmalertChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VmalertConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("vmalert adresi gerekli")
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("vmalert adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	groups := bsTubes(c.Groups)
	if len(groups) > 50 {
		return nil, invalid("En çok 50 grup girilebilir")
	}
	for _, g := range groups {
		if len(g) > 200 {
			return nil, invalid("vmalert grup adı geçersiz")
		}
	}
	c.Groups = strings.Join(groups, ",")
	if c.MaxErrors < 0 || c.MaxErrors > 10000 {
		return nil, invalid("En çok hatalı kural 0-10000 olmalı")
	}
	if c.MaxFiring < 0 || c.MaxFiring > 100000 {
		return nil, invalid("En çok tetiklenen uyarı 0-100000 olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("vmalert kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if len(c.Password) > 4096 {
		return nil, invalid("vmalert parolası çok uzun")
	}
	return encode(c), nil
}

func (vmalertChecker) Target(raw json.RawMessage) string {
	var c VmalertConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type vmalertRules struct {
	Status string `json:"status"`
	Data   struct {
		Groups []struct {
			ID    string `json:"id"`
			Name  string `json:"name"`
			Rules []struct {
				Name      string `json:"name"`
				Health    string `json:"health"`
				LastError string `json:"lastError"`
			} `json:"rules"`
		} `json:"groups"`
	} `json:"data"`
}

type vmalertAlerts struct {
	Status string `json:"status"`
	Data   struct {
		Alerts []struct {
			State   string `json:"state"`
			GroupID string `json:"group_id"`
		} `json:"alerts"`
	} `json:"data"`
}

// vmalertRulesVerdict kural listesini değerlendirir (saf). Dönen ids
// süzgeçteki grupların kimlikleri (süzgeç yoksa nil = hepsi).
// vmalertErrTail uzun kural hatasının sonunu verir: vmalert önce sorguyu ve adresi, asıl nedeni en sonda yazar.
func vmalertErrTail(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimSuffix(s, "; try -enableTCP6 command-line flag for dialing ipv6 addresses")
	s = strings.TrimRight(s, "\"}\n ")
	r := []rune(s)
	if len(r) <= 120 {
		return s
	}
	return "…" + string(r[len(r)-120:])
}

func vmalertRulesVerdict(c VmalertConfig, r vmalertRules) (ok bool, msg string, ids map[string]bool, rules int) {
	groups := r.Data.Groups
	var bad []string
	if want := bsTubes(c.Groups); len(want) > 0 {
		ids = map[string]bool{}
		byName := map[string]bool{}
		for _, g := range groups {
			byName[g.Name] = true
		}
		for _, w := range want {
			if !byName[w] {
				bad = append(bad, fmt.Sprintf("grup %s bulunamadı", w))
			}
		}
		sel := groups[:0:0]
		for _, g := range groups {
			for _, w := range want {
				if g.Name == w {
					sel = append(sel, g)
					ids[g.ID] = true
					break
				}
			}
		}
		groups = sel
	}
	var errs []string
	for _, g := range groups {
		for _, rl := range g.Rules {
			rules++
			if rl.Health != "err" {
				continue
			}
			if rl.LastError != "" {
				errs = append(errs, fmt.Sprintf("%s/%s: %s", g.Name, rl.Name, vmalertErrTail(rl.LastError)))
			} else {
				errs = append(errs, g.Name+"/"+rl.Name)
			}
		}
	}
	if len(errs) > c.MaxErrors {
		head := errs
		if len(head) > 3 {
			head = append(head[:3:3], fmt.Sprintf("+%d", len(errs)-3))
		}
		bad = append(bad, fmt.Sprintf("hatalı kural %d, en çok %d (%s)", len(errs), c.MaxErrors, strings.Join(head, "; ")))
	}
	if len(bad) > 0 {
		return false, "vmalert: " + strings.Join(bad, "; "), ids, rules
	}
	return true, fmt.Sprintf("vmalert çalışıyor: %d grup, %d kural, %d hatalı", len(groups), rules, len(errs)), ids, rules
}

func (vmalertChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VmalertConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string, v any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		code := resp.StatusCode
		var r Result
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r = fail(fmt.Sprintf("vmalert erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
		case code >= 300 && code < 400:
			r = fail(fmt.Sprintf("vmalert yönlendirdi (HTTP %d): adresi denetleyin", code))
		case code == http.StatusNotFound:
			r = fail("vmalert API bulunamadı (HTTP 404): vmalert adresini (varsayılan 8880) denetleyin")
		case code != http.StatusOK:
			r = fail(fmt.Sprintf("vmalert yanıtı HTTP %d", code))
		case json.Unmarshal(b, v) != nil:
			r = fail("vmalert yanıtı okunamadı")
		default:
			return nil
		}
		return &r
	}
	var rules vmalertRules
	if r := get("/api/v1/rules", &rules); r != nil {
		return *r
	}
	if rules.Status != "success" {
		return fail("vmalert beklenmeyen yanıt: /api/v1/rules {\"status\":\"success\"} döndürmedi")
	}
	ok, msg, ids, _ := vmalertRulesVerdict(c, rules)
	if !ok || c.MaxFiring <= 0 {
		return Result{Up: ok, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	var alerts vmalertAlerts
	if r := get("/api/v1/alerts", &alerts); r != nil {
		return *r
	}
	if alerts.Status != "success" {
		return fail("vmalert beklenmeyen yanıt: /api/v1/alerts {\"status\":\"success\"} döndürmedi")
	}
	firing := 0
	for _, a := range alerts.Data.Alerts {
		if a.State == "firing" && (ids == nil || ids[a.GroupID]) {
			firing++
		}
	}
	if firing > c.MaxFiring {
		return fail(fmt.Sprintf("vmalert: tetiklenen uyarı %d, en çok %d", firing, c.MaxFiring))
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg + fmt.Sprintf(", %d uyarı tetiklendi", firing)}
}
