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

// *arr uygulamaları (Sonarr, Radarr, Lidarr, Readarr, Prowlarr). X-Api-Key ile
// GET /api/{v3|v1}/health sorun listesi: type error olan sorun down, warning
// iletide (warn_down ile down). ignore_sources ile kaynak adı (ör. UpdateCheck)
// yok sayılır. /system/status sürümü iletiye (hata olursa yok sayılır).

type ArrConfig struct {
	URL           string `json:"url"` // ör. http://10.0.0.5:8989
	App           string `json:"app"` // sonarr | radarr | lidarr | readarr | prowlarr
	APIKey        string `json:"api_key"`
	IgnoreSources string `json:"ignore_sources,omitempty"`
	WarnDown      bool   `json:"warn_down,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

var arrApps = map[string]struct{ name, ver string }{
	"sonarr":   {"Sonarr", "v3"},
	"radarr":   {"Radarr", "v3"},
	"lidarr":   {"Lidarr", "v1"},
	"readarr":  {"Readarr", "v1"},
	"prowlarr": {"Prowlarr", "v1"},
}

type arrChecker struct{}

func init() { Register("arr", arrChecker{}) }

func (arrChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ArrConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "system", "settings", "activity", "calendar", "wanted", "login", "add", "history", "search")
	if c.URL == "" {
		return nil, invalid("Uygulama adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Uygulama adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.App = strings.ToLower(strings.TrimSpace(c.App))
	if c.App == "" {
		c.App = "sonarr"
	}
	if _, ok := arrApps[c.App]; !ok {
		return nil, invalid("Uygulama sonarr, radarr, lidarr, readarr ya da prowlarr olmalı")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("API anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, " \r\n") {
		return nil, invalid("API anahtarı geçersiz")
	}
	src := bsTubes(c.IgnoreSources)
	if len(src) > 50 {
		return nil, invalid("En çok 50 kaynak yok sayılabilir")
	}
	for _, s := range src {
		if len(s) > 100 || strings.ContainsAny(s, "\r\n") {
			return nil, invalid("Yok sayılan kaynak adı geçersiz")
		}
	}
	c.IgnoreSources = strings.Join(src, ",")
	return encode(c), nil
}

func (arrChecker) Target(raw json.RawMessage) string {
	var c ArrConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type arrIssue struct {
	Source  string `json:"source"`
	Type    string `json:"type"`
	Message string `json:"message"`
}

// arrEval sağlık listesini değerlendirir (saf).
func arrEval(c ArrConfig, name, version string, issues []arrIssue) (bool, string) {
	skip := map[string]bool{}
	for _, s := range bsTubes(c.IgnoreSources) {
		skip[strings.ToLower(s)] = true
	}
	var errs, warns []string
	for _, i := range issues {
		if skip[strings.ToLower(strings.TrimSpace(i.Source))] {
			continue
		}
		line := gatusClip(i.Source, 60)
		if m := gatusClip(i.Message, 100); m != "" {
			line += ": " + m
		}
		switch strings.ToLower(i.Type) {
		case "error":
			errs = append(errs, line)
		case "warning":
			warns = append(warns, line)
		}
	}
	list := func(l []string) string {
		more := ""
		if len(l) > 3 {
			more = fmt.Sprintf(" (+%d)", len(l)-3)
			l = l[:3]
		}
		return strings.Join(l, "; ") + more
	}
	if version != "" {
		name += " " + version
	}
	switch {
	case len(errs) > 0:
		return false, fmt.Sprintf("%s: %d sağlık hatası: %s", name, len(errs), list(errs))
	case len(warns) > 0 && c.WarnDown:
		return false, fmt.Sprintf("%s: %d sağlık uyarısı: %s", name, len(warns), list(warns))
	case len(warns) > 0:
		return true, fmt.Sprintf("%s çalışıyor, %d sağlık uyarısı: %s", name, len(warns), list(warns))
	}
	return true, fmt.Sprintf("%s sağlık denetimi temiz", name)
}

func (arrChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ArrConfig
	json.Unmarshal(raw, &c)
	app, ok := arrApps[c.App]
	if !ok {
		app = arrApps["sonarr"]
	}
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
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/"+app.ver+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-Api-Key", c.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/health")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("%s API anahtarını reddetti (HTTP %d): Ayarlar > Genel'deki anahtarı denetleyin", app.name, code))
	case code == http.StatusNotFound:
		return fail(fmt.Sprintf("%s sağlık ucu bulunamadı (HTTP 404): adresi ve uygulama türünü denetleyin", app.name))
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("%s yönlendirdi (HTTP %d): adresi (URL Base) denetleyin", app.name, code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("%s yanıtı HTTP %d", app.name, code))
	}
	var issues []arrIssue
	if json.Unmarshal(body, &issues) != nil {
		return fail(fmt.Sprintf("%s sağlık yanıtı okunamadı: adres %s değil olabilir", app.name, app.name))
	}
	// Yanıt veren uygulama seçilenden farklıysa (API'ler birbirine uyar) iletide gerçek ad yazar.
	name, version := app.name, ""
	if sc, sb, err := get("/system/status"); err == nil && sc == http.StatusOK {
		var st struct {
			AppName string `json:"appName"`
			Version string `json:"version"`
		}
		if json.Unmarshal(sb, &st) == nil {
			version = gatusClip(st.Version, 40)
			if n := gatusClip(st.AppName, 40); n != "" {
				name = n
			}
		}
	}
	up, msg := arrEval(c, name, version, issues)
	return Result{Up: up, PingMs: ping, Message: msg}
}
