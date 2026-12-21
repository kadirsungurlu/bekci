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

// FortiGate izleyicisi (FortiOS REST API). REST API yönetici belirteci
// Authorization: Bearer ile gönderilir. GET /api/v2/monitor/system/status
// erişim ve kimlik denetimi + model/sürüm; GET
// /api/v2/monitor/system/resource/usage (tek istek, tüm kaynaklar) CPU ve bellek "current" yüzdesi
// max_cpu_pct / max_mem_pct sınırını aşarsa down (0 kapatır);
// min_ha_peers > 0 ise GET /api/v2/monitor/system/ha-peer üye sayısı
// bundan azsa down. Yalnız okuma; yönlendirme izlenmez, belirteç iletiye
// girmez.

type FortiGateConfig struct {
	URL        string `json:"url"`
	Token      string `json:"token"`
	MaxCPUPct  int    `json:"max_cpu_pct"`
	MaxMemPct  int    `json:"max_mem_pct"`
	MinHAPeers int    `json:"min_ha_peers"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type fortigateChecker struct{}

func init() { Register("fortigate", fortigateChecker{}) }

func (fortigateChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FortiGateConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("FortiGate adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("FortiGate adresi http:// ya da https:// ile başlamalı, yol, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if c.Token == "" {
		return nil, invalid("FortiGate API belirteci gerekli")
	}
	if len(c.Token) > 512 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("FortiGate API belirteci geçersiz")
	}
	if c.MaxCPUPct < 0 || c.MaxCPUPct > 100 || c.MaxMemPct < 0 || c.MaxMemPct > 100 {
		return nil, invalid("FortiGate CPU ve bellek sınırı 0-100 olmalı")
	}
	if c.MinHAPeers < 0 || c.MinHAPeers > 16 {
		return nil, invalid("FortiGate HA üye sayısı 0-16 olmalı")
	}
	return encode(c), nil
}

func (fortigateChecker) Target(raw json.RawMessage) string {
	var c FortiGateConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// fortigateHTTP ortak HTTP durum değerlendirmesi (saf); ok değilse ileti döner.
func fortigateHTTP(code int, ctype string) (bool, string) {
	switch {
	case code == http.StatusUnauthorized:
		return false, "FortiGate belirteci reddedildi (HTTP 401): belirteci ve yönetici hesabının güvenilir ana makine (trusthost) listesini denetleyin"
	case code == http.StatusForbidden:
		return false, "FortiGate isteği reddetti (HTTP 403): yönetici profili bu bilgiyi okuma izni vermiyor"
	case code == http.StatusNotFound:
		return false, "FortiGate API ucu bulunamadı (HTTP 404): adres FortiGate yönetim arayüzü değil olabilir"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("FortiGate yönlendirdi (HTTP %d): adresi https:// ve yönetim portuyla yazın", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("FortiGate yanıtı HTTP %d", code)
	case !strings.Contains(strings.ToLower(ctype), "json"):
		return false, "FortiGate yanıtı okunamadı: adres FortiGate değil olabilir"
	}
	return true, ""
}

// fortigateStatus /monitor/system/status yanıtından model ve sürümü çıkarır (saf).
func fortigateStatus(body []byte) (string, bool) {
	var r struct {
		Version string `json:"version"`
		Build   int    `json:"build"`
		Serial  string `json:"serial"`
		Results struct {
			ModelName   string `json:"model_name"`
			ModelNumber string `json:"model_number"`
			Model       string `json:"model"`
			Hostname    string `json:"hostname"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &r) != nil || (r.Version == "" && r.Serial == "") {
		return "", false
	}
	model := strings.TrimSpace(r.Results.ModelName + " " + r.Results.ModelNumber)
	if model == "" {
		model = r.Results.Model
	}
	if model == "" {
		model = "FortiGate"
	}
	v := strings.TrimSpace(model + " " + r.Version)
	if r.Build > 0 {
		v += fmt.Sprintf(" build %d", r.Build)
	}
	return truncate(v, 80), true
}

// fortigateUsage /monitor/system/resource/usage yanıtını değerlendirir (saf).
func fortigateUsage(c FortiGateConfig, body []byte) (bool, string) {
	var r struct {
		Results map[string][]struct {
			Current *float64 `json:"current"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &r) != nil || r.Results == nil {
		return false, "FortiGate kaynak kullanımı okunamadı"
	}
	pick := func(k string) (int, bool) {
		s := r.Results[k]
		if len(s) == 0 || s[0].Current == nil {
			return 0, false
		}
		return int(*s[0].Current + 0.5), true
	}
	cpu, okc := pick("cpu")
	mem, okm := pick("mem")
	if !okc && !okm {
		return false, "FortiGate kaynak kullanımı okunamadı"
	}
	if okc && c.MaxCPUPct > 0 && cpu > c.MaxCPUPct {
		return false, fmt.Sprintf("FortiGate CPU kullanımı %%%d (sınır %%%d)", cpu, c.MaxCPUPct)
	}
	if okm && c.MaxMemPct > 0 && mem > c.MaxMemPct {
		return false, fmt.Sprintf("FortiGate bellek kullanımı %%%d (sınır %%%d)", mem, c.MaxMemPct)
	}
	switch {
	case okc && okm:
		return true, fmt.Sprintf("FortiGate çalışıyor: CPU %%%d, bellek %%%d", cpu, mem)
	case okc:
		return true, fmt.Sprintf("FortiGate çalışıyor: CPU %%%d", cpu)
	}
	return true, fmt.Sprintf("FortiGate çalışıyor: bellek %%%d", mem)
}

// fortigateHA /monitor/system/ha-peer yanıtını değerlendirir (saf).
func fortigateHA(c FortiGateConfig, body []byte) (bool, string) {
	var r struct {
		Results []struct {
			Hostname string `json:"hostname"`
			Serial   string `json:"serial_no"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &r) != nil {
		return false, "FortiGate HA bilgisi okunamadı"
	}
	n := len(r.Results)
	if n < c.MinHAPeers {
		return false, fmt.Sprintf("FortiGate HA kümesinde %d üye var (en az %d bekleniyor)", n, c.MinHAPeers)
	}
	return true, fmt.Sprintf("HA kümesinde %d üye", n)
}

func (fortigateChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FortiGateConfig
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
	get := func(path string) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get(`/api/v2/monitor/system/status`)
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if ok, msg := fortigateHTTP(code, ctype); !ok {
		return fail(msg)
	}
	version, ok := fortigateStatus(body)
	if !ok {
		return fail("FortiGate yanıtı okunamadı: adres FortiGate değil olabilir")
	}
	code, ctype, body, err = get(`/api/v2/monitor/system/resource/usage?interval=1-min`)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if ok, msg := fortigateHTTP(code, ctype); !ok {
		return fail(msg)
	}
	ok, msg := fortigateUsage(c, body)
	if !ok {
		return fail(msg)
	}
	if c.MinHAPeers > 0 {
		code, ctype, body, err = get(`/api/v2/monitor/system/ha-peer`)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		if ok, m := fortigateHTTP(code, ctype); !ok {
			return fail(m)
		}
		ok, m := fortigateHA(c, body)
		if !ok {
			return fail(m)
		}
		msg += "; " + m
	}
	msg += "; " + fmt.Sprintf("FortiGate sürümü %s", version)
	return Result{Up: true, PingMs: ping, Message: msg}
}
