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

// LibreNMS izleyicisi. GET /api/v0/devices?type=down "X-Auth-Token" ile okunur
// (salt okunur kullanıcının belirteci yeter). Yoksayılan (ignore) ve devre dışı
// (disabled) cihazlar sayılmaz. Kapalı cihaz sayısı max_down sınırını aşarsa
// down; ilk 5 ad iletide. names (virgülle, sonda * önek) süzgeci hostname,
// sysName ya da görünen adla eşleşen cihazları sayar. Sağlıklıyken
// /api/v0/alerts?state=1 açık uyarı sayısı iletiye eklenir; alerts_down açıksa
// açık uyarı varken down. /api/v0/system sürümü iletiye eklenir. Yönlendirme
// izlenmez.

type LibreNMSConfig struct {
	URL        string `json:"url"`             // ör. https://librenms.ornek.com
	Token      string `json:"token,omitempty"` // API belirteci (X-Auth-Token)
	Names      string `json:"names,omitempty"`
	MaxDown    int    `json:"max_down"`
	AlertsDown bool   `json:"alerts_down,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type librenmsChecker struct{}

func init() { Register("librenms", librenmsChecker{}) }

func (librenmsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LibreNMSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/devices/state=down, /device/device=1/...)
	// köke iner; sorgu ve "#..." düşer.
	c.URL = panoKoku(c.URL, "devices", "device", "alerts", "alert-log", "overview", "dashboard", "settings", "eventlog", "ports", "health", "apps", "inventory", "graphs")
	c.URL = strings.TrimSuffix(c.URL, "/api/v0")
	c.URL = strings.TrimSuffix(c.URL, "/api")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("LibreNMS adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("LibreNMS adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("LibreNMS API belirteci gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("LibreNMS API belirteci geçersiz")
	}
	parts := argocdList(c.Names)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("LibreNMS cihaz süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("En çok kapalı cihaz 0-100000 olmalı")
	}
	return encode(c), nil
}

func (librenmsChecker) Target(raw json.RawMessage) string {
	var c LibreNMSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// librenmsNum sayı ya da dize olarak gelen 0/1 alanlarını okur.
type librenmsNum int

func (n *librenmsNum) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	*n = 0
	if s == "1" || s == "true" {
		*n = 1
	}
	return nil
}

// librenmsVerdict kapalı cihaz listesini değerlendirir (saf).
func librenmsVerdict(c LibreNMSConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("LibreNMS API belirteci reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return false, "LibreNMS API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("LibreNMS yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("LibreNMS yanıtı HTTP %d", code)
	}
	var resp struct {
		Status  string `json:"status"`
		Devices []struct {
			Hostname string      `json:"hostname"`
			SysName  string      `json:"sysName"`
			Display  string      `json:"display"`
			Ignore   librenmsNum `json:"ignore"`
			Disabled librenmsNum `json:"disabled"`
		} `json:"devices"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Status != "ok" {
		return false, "LibreNMS yanıtı okunamadı: adres LibreNMS API'si değil olabilir"
	}
	var names []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	var bad []string
	for _, d := range resp.Devices {
		if d.Ignore == 1 || d.Disabled == 1 {
			continue
		}
		if names != nil && !netbirdMatch(names, d.Hostname) && !netbirdMatch(names, d.SysName) && !(d.Display != "" && netbirdMatch(names, d.Display)) {
			continue
		}
		name := d.Display
		if name == "" {
			name = d.Hostname
		}
		bad = append(bad, truncate(name, 60))
	}
	if len(bad) > c.MaxDown {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("LibreNMS: %d cihaz kapalı: %s", len(bad), strings.Join(list, ", "))
	}
	if len(bad) > 0 {
		return true, fmt.Sprintf("LibreNMS çalışıyor: %d cihaz kapalı", len(bad))
	}
	return true, "LibreNMS çalışıyor: kapalı cihaz yok"
}

// librenmsAlerts /api/v0/alerts?state=1 yanıtından açık uyarı sayısını okur; okunamazsa -1.
func librenmsAlerts(body []byte) int {
	var resp struct {
		Status string            `json:"status"`
		Alerts []json.RawMessage `json:"alerts"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Status != "ok" {
		return -1
	}
	return len(resp.Alerts)
}

// librenmsVersion /api/v0/system yanıtından local_ver sürümünü okur.
func librenmsVersion(body []byte) string {
	var resp struct {
		System []struct {
			LocalVer string `json:"local_ver"`
		} `json:"system"`
	}
	if json.Unmarshal(body, &resp) != nil || len(resp.System) == 0 {
		return ""
	}
	v := strings.TrimSpace(resp.System[0].LocalVer)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t") {
		return ""
	}
	return v
}

func (librenmsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LibreNMSConfig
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
		req.Header.Set("X-Auth-Token", c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/api/v0/devices?type=down", 32<<20)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	up, msg := librenmsVerdict(c, code, ctype, body)
	if !up {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if ac, _, ab, err := get("/api/v0/alerts?state=1", 16<<20); err == nil && ac == http.StatusOK {
		if n := librenmsAlerts(ab); n > 0 {
			if c.AlertsDown {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("LibreNMS: %d açık uyarı var", n)}
			}
			msg += "; " + fmt.Sprintf("%d açık uyarı", n)
		}
	}
	if vc, _, vb, err := get("/api/v0/system", 64<<10); err == nil && vc == http.StatusOK {
		if v := librenmsVersion(vb); v != "" {
			msg += "; " + fmt.Sprintf("LibreNMS sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
