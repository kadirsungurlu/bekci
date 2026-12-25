package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// JFrog Artifactory izleyicisi. Kimliksiz GET <adres>/api/system/ping: yanıt
// 200 ve gövde "OK" değilse down. Erişim belirteci verilirse /api/system/version
// ile sürüm iletiye eklenir ve GET /api/storageinfo (yönetici belirteci ister)
// dosya deposu özeti okunur: usedSpace içindeki yüzde max_used_pct sınırını
// aşarsa down (0 kapatır); bulut depolamada yüzde yoksa doluluk atlanır.
// Arayüz adresi (/ui/...) köke indirilir, yol boşsa /artifactory eklenir. Yalnız okuma; yönlendirme
// izlenmez, belirteç iletiye girmez.

type ArtifactoryConfig struct {
	URL        string `json:"url"`
	Token      string `json:"token,omitempty"`
	MaxUsedPct int    `json:"max_used_pct"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type artifactoryChecker struct{}

func init() { Register("artifactory", artifactoryChecker{}) }

func (artifactoryChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ArtifactoryConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// arayüz /ui/... altında, eski sürümlerde /artifactory/webapp/...; API kökü /artifactory
	c.URL = panoKoku(c.URL, "ui", "webapp", "api")
	if c.URL == "" {
		return nil, invalid("Artifactory adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Artifactory adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if u.Path == "" {
		c.URL += "/artifactory"
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Artifactory belirteci geçersiz")
	}
	if c.MaxUsedPct < 0 || c.MaxUsedPct > 100 {
		return nil, invalid("Artifactory doluluk sınırı 0-100 olmalı")
	}
	return encode(c), nil
}

func (artifactoryChecker) Target(raw json.RawMessage) string {
	var c ArtifactoryConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// artifactoryPing /api/system/ping yanıtını değerlendirir (saf).
func artifactoryPing(code int, body []byte) (bool, string) {
	text := strings.TrimSpace(string(body))
	switch {
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Artifactory yönlendirdi (HTTP %d): adresi denetleyin (yol genelde /artifactory)", code)
	case code == http.StatusNotFound:
		return false, "Artifactory ping ucu bulunamadı (HTTP 404): adresi denetleyin (yol genelde /artifactory)"
	case code == http.StatusUnauthorized:
		// ping kimliksizdir; /artifactory/<depo> gibi yanlış yol 401 döner
		return false, "Artifactory ping ucu kimlik istedi (HTTP 401): adres /artifactory ile bitmeli, depo yolu içermemeli; doğruysa öndeki vekil sunucu kimlik istiyor olabilir"
	case code == http.StatusForbidden:
		// Artifactory uygulaması yüklenemeyince doğrudan port (8081) Tomcat'in 403 sayfasını verir
		return false, "Artifactory yanıtı HTTP 403: servis henüz açılmamış ya da başlatılamamış olabilir (Artifactory günlüğüne bakın); öndeki vekil sunucu da engelliyor olabilir"
	case code != http.StatusOK:
		if text != "" && len(text) < 200 && !strings.HasPrefix(text, "<") {
			return false, fmt.Sprintf("Artifactory yanıtı HTTP %d: %s", code, truncate(text, 120))
		}
		return false, fmt.Sprintf("Artifactory yanıtı HTTP %d", code)
	case text != "OK":
		return false, "Artifactory yanıtı okunamadı: adres Artifactory değil olabilir"
	}
	return true, ""
}

var artifactoryPctRe = regexp.MustCompile(`\(\s*([0-9]+(?:[.,][0-9]+)?)\s*%\s*\)`)

// artifactoryStorage /api/storageinfo yanıtını değerlendirir (saf).
func artifactoryStorage(c ArtifactoryConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized:
		return false, "Artifactory belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return false, "Artifactory depolama bilgisi yönetici belirteci ister (HTTP 403)"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Artifactory yönlendirdi (HTTP %d): adresi denetleyin (yol genelde /artifactory)", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Artifactory depolama bilgisi HTTP %d", code)
	}
	var resp struct {
		FileStore *struct {
			StorageType string `json:"storageType"`
			TotalSpace  string `json:"totalSpace"`
			UsedSpace   string `json:"usedSpace"`
		} `json:"fileStoreSummary"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.FileStore == nil {
		return false, "Artifactory depolama yanıtı okunamadı"
	}
	fs := resp.FileStore
	kind := truncate(strings.TrimSpace(fs.StorageType), 40)
	if kind == "" {
		kind = "?"
	}
	m := artifactoryPctRe.FindStringSubmatch(fs.UsedSpace)
	if m == nil {
		return true, fmt.Sprintf("Artifactory çalışıyor: depolama türü %s", kind)
	}
	pct, err := strconv.ParseFloat(strings.ReplaceAll(m[1], ",", "."), 64)
	if err != nil {
		return true, fmt.Sprintf("Artifactory çalışıyor: depolama türü %s", kind)
	}
	used := int(pct + 0.5)
	if c.MaxUsedPct > 0 && pct > float64(c.MaxUsedPct) {
		return false, fmt.Sprintf("Artifactory dosya deposu %%%d dolu (sınır %%%d): %s / %s", used, c.MaxUsedPct, truncate(strings.TrimSpace(fs.UsedSpace), 40), truncate(strings.TrimSpace(fs.TotalSpace), 40))
	}
	return true, fmt.Sprintf("Artifactory çalışıyor: depolama %%%d dolu (%s)", used, kind)
}

func (artifactoryChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ArtifactoryConfig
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
	get := func(path string, auth bool) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		if auth {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, _, body, err := get("/api/system/ping", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if ok, msg := artifactoryPing(code, body); !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if c.Token == "" {
		return Result{Up: true, PingMs: ping, Message: "Artifactory çalışıyor: ping OK"}
	}
	code, ctype, body, err := get("/api/storageinfo", true)
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
	}
	ok, msg := artifactoryStorage(c, code, ctype, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if code, ctype, body, err = get("/api/system/version", true); err == nil && code == http.StatusOK && strings.Contains(strings.ToLower(ctype), "json") {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &v) == nil && v.Version != "" {
			msg += "; " + fmt.Sprintf("Artifactory sürümü %s", truncate(v.Version, 40))
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
