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

// TrueNAS izleyicisi (SCALE / CORE REST API v2.0). Bearer API anahtarıyla
// GET /api/v2.0/pool okunur: status ONLINE olmayan ya da healthy false olan
// havuz sorunlu sayılır; sayı max_down sınırını aşarsa down, ilk 5 ad
// durumuyla iletide. GET /api/v2.0/alert/list ile kapatılmamış (dismissed
// false) CRITICAL/ERROR/ALERT/EMERGENCY uyarı sayısı max_alerts sınırını
// aşarsa down (ilk 5 uyarı sınıfı iletide); WARNING uyarılar yalnız iletide.
// Sağlıklıyken GET /api/v2.0/system/version sürümü iletiye eklenir.
// Yönlendirme izlenmez (TrueNAS 25.04+ HTTP'ye düşen anahtarı iptal eder).

type TrueNASConfig struct {
	URL       string `json:"url"` // ör. https://nas.ornek.com
	Token     string `json:"token,omitempty"`
	MaxDown   int    `json:"max_down"`
	MaxAlerts int    `json:"max_alerts"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type truenasChecker struct{}

func init() { Register("truenas", truenasChecker{}) }

func (truenasChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TrueNASConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/api/v2.0", "/api", "/ui"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("TrueNAS adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("TrueNAS adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("TrueNAS API anahtarı gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n") || len(c.Token) > 512 {
		return nil, invalid("TrueNAS API anahtarı boşluk içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("TrueNAS sorunlu havuz sınırı 0-10000 olmalı")
	}
	if c.MaxAlerts < 0 || c.MaxAlerts > 10000 {
		return nil, invalid("TrueNAS kritik uyarı sınırı 0-10000 olmalı")
	}
	return encode(c), nil
}

func (truenasChecker) Target(raw json.RawMessage) string {
	var c TrueNASConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type truenasPool struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Healthy *bool  `json:"healthy"`
}

type truenasAlert struct {
	Level     string `json:"level"`
	Klass     string `json:"klass"`
	Dismissed bool   `json:"dismissed"`
}

// truenasVerdict havuz ve uyarı listelerini değerlendirir (saf).
func truenasVerdict(c TrueNASConfig, pools []truenasPool, alerts []truenasAlert) (bool, string) {
	var bad []string
	for _, p := range pools {
		st := strings.ToUpper(strings.TrimSpace(p.Status))
		if st == "ONLINE" && (p.Healthy == nil || *p.Healthy) {
			continue
		}
		label := st
		if st == "ONLINE" {
			label = "unhealthy"
		} else if st == "" {
			label = "?"
		}
		bad = append(bad, truncate(p.Name, 60)+" ("+truncate(label, 30)+")")
	}
	var crit []string
	seen := map[string]bool{}
	ncrit, warn := 0, 0
	for _, a := range alerts {
		if a.Dismissed {
			continue
		}
		switch strings.ToUpper(a.Level) {
		case "CRITICAL", "ERROR", "ALERT", "EMERGENCY":
			ncrit++
			k := truncate(strings.TrimSpace(a.Klass), 60)
			if k == "" {
				k = "?"
			}
			if !seen[k] {
				seen[k] = true
				crit = append(crit, k)
			}
		case "WARNING":
			warn++
		}
	}
	var down []string
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			down = append(down, fmt.Sprintf("TrueNAS: %d/%d havuz sorunlu: %s ve %d havuz daha", len(bad), len(pools), strings.Join(bad[:5], ", "), len(bad)-5))
		} else {
			down = append(down, fmt.Sprintf("TrueNAS: %d/%d havuz sorunlu: %s", len(bad), len(pools), strings.Join(bad, ", ")))
		}
	}
	if ncrit > c.MaxAlerts {
		if len(crit) > 5 {
			down = append(down, fmt.Sprintf("TrueNAS: %d kritik uyarı: %s ve %d tür daha", ncrit, strings.Join(crit[:5], ", "), len(crit)-5))
		} else {
			down = append(down, fmt.Sprintf("TrueNAS: %d kritik uyarı: %s", ncrit, strings.Join(crit, ", ")))
		}
	}
	if len(down) > 0 {
		return false, strings.Join(down, "; ")
	}
	msg := fmt.Sprintf("TrueNAS çalışıyor: %d havuz", len(pools))
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if ncrit > 0 {
		msg += "; " + fmt.Sprintf("kritik uyarı %d (sınır %d)", ncrit, c.MaxAlerts)
	}
	if warn > 0 {
		msg += "; " + fmt.Sprintf("uyarı %d", warn)
	}
	return true, msg
}

// truenasVersion GET /api/v2.0/system/version yanıtını (JSON metin) okur.
func truenasVersion(body []byte) string {
	var v string
	if json.Unmarshal(body, &v) != nil {
		return ""
	}
	v = strings.TrimSpace(v)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (truenasChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TrueNASConfig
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
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	read := func(path string, out any, first bool) *Result {
		code, ctype, body, err := get(path, 16<<20)
		if first {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = ping
			return &r
		}
		var r Result
		switch {
		case code == http.StatusUnauthorized:
			r = fail("TrueNAS kimliği reddetti (HTTP 401): API anahtarını denetleyin; HTTP üzerinden kullanılan anahtarı TrueNAS iptal eder, https kullanın")
		case code == http.StatusForbidden:
			r = fail("TrueNAS erişimi reddetti (HTTP 403): anahtarın kullanıcısına salt okunur yönetici (Read-Only Admin) rolü verin")
		case code == http.StatusNotFound:
			r = fail("TrueNAS API ucu bulunamadı (HTTP 404): adresi denetleyin; bu sürümde REST API kapalı olabilir")
		case code >= 300 && code < 400:
			r = fail(fmt.Sprintf("TrueNAS yönlendirdi (HTTP %d): adresi https:// ile yazın", code))
		case code != http.StatusOK:
			r = fail(fmt.Sprintf("TrueNAS yanıtı HTTP %d", code))
		case !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, out) != nil:
			r = fail("TrueNAS yanıtı okunamadı: adres TrueNAS API'si değil olabilir")
		default:
			return nil
		}
		return &r
	}
	var pools []truenasPool
	if r := read("/api/v2.0/pool", &pools, true); r != nil {
		return *r
	}
	var alerts []truenasAlert
	if r := read("/api/v2.0/alert/list", &alerts, false); r != nil {
		return *r
	}
	up, msg := truenasVerdict(c, pools, alerts)
	if !up {
		return fail(msg)
	}
	if vc, _, vb, err := get("/api/v2.0/system/version", 64<<10); err == nil && vc == http.StatusOK {
		if v := truenasVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("TrueNAS sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
