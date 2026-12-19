package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Prefect izleyicisi (Prefect 2.x/3.x sunucusu ya da Prefect Cloud çalışma
// alanı). Adres API köküdür (ör. http://host:4200/api). Her denetimde
// GET /health okunur; check_pools açıkken POST /work_pools/filter ile
// duraklatılmamış iş havuzlarından NOT_READY olanlar (çalışan işçisi yok)
// max_not_ready'yi aşarsa, check_late açıkken POST /flow_runs/count ile
// Late durumundaki akış sayısı max_late'i aşarsa down. Prefect Cloud için
// API anahtarı (Bearer), kendi sunucusunda PREFECT_SERVER_API_AUTH_STRING
// ("kullanıcı:parola", Basic) kullanılır.

type PrefectConfig struct {
	URL         string `json:"url"`
	APIKey      string `json:"api_key,omitempty"`
	AuthString  string `json:"auth_string,omitempty"`
	CheckPools  bool   `json:"check_pools,omitempty"`
	Pools       string `json:"pools,omitempty"` // virgülle havuz adı; boşsa hepsi
	MaxNotReady int    `json:"max_not_ready,omitempty"`
	CheckLate   bool   `json:"check_late,omitempty"`
	MaxLate     int    `json:"max_late,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type prefectChecker struct{}

func init() { Register("prefect", prefectChecker{}) }

func (prefectChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PrefectConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.AuthString = strings.TrimSpace(c.AuthString)
	if c.URL == "" {
		return nil, invalid("Prefect API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Prefect API adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Prefect API adresinde sorgu ya da kimlik olmamalı")
	}
	if c.AuthString != "" && !strings.Contains(c.AuthString, ":") {
		return nil, invalid("Kimlik dizesi kullanıcı:parola biçiminde olmalı")
	}
	list := caddyList(c.Pools)
	if len(list) > 50 {
		return nil, invalid("En çok 50 ad girilebilir")
	}
	for _, n := range list {
		if len(n) > 200 || strings.ContainsAny(n, "\r\n\t") {
			return nil, invalid("Geçersiz ad: %s", n)
		}
	}
	c.Pools = strings.Join(list, ",")
	if !c.CheckPools {
		c.Pools, c.MaxNotReady = "", 0
	}
	if c.MaxNotReady < 0 || c.MaxNotReady > 10000 {
		return nil, invalid("Hazır olmayan havuz sınırı 0-10000 arasında olmalı")
	}
	if c.MaxLate < 0 || c.MaxLate > 1000000 {
		return nil, invalid("Geciken akış sınırı 0-1000000 arasında olmalı")
	}
	if !c.CheckLate {
		c.MaxLate = 0
	}
	return encode(c), nil
}

func (prefectChecker) Target(raw json.RawMessage) string {
	var c PrefectConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type prefectPool struct {
	Name     string `json:"name"`
	Type     string `json:"type"`
	Status   string `json:"status"`
	IsPaused bool   `json:"is_paused"`
}

// prefectPoolsVerdict iş havuzu listesini değerlendirir (saf). Boş ileti =
// sorun yok; ikinci dönüş özet parçasıdır.
func prefectPoolsVerdict(c PrefectConfig, pools []prefectPool) (string, string) {
	want := caddyList(c.Pools)
	byName := map[string]prefectPool{}
	for _, p := range pools {
		byName[p.Name] = p
	}
	var sel []prefectPool
	if len(want) > 0 {
		for _, n := range want {
			p, ok := byName[n]
			if !ok {
				return fmt.Sprintf("Prefect iş havuzu bulunamadı: %s", n), ""
			}
			sel = append(sel, p)
		}
	} else {
		sel = pools
	}
	var bad []string
	active := 0
	for _, p := range sel {
		if p.IsPaused || p.Status == "PAUSED" {
			continue
		}
		active++
		if p.Status == "NOT_READY" {
			bad = append(bad, p.Name)
		}
	}
	if len(bad) > c.MaxNotReady {
		shown := bad
		if len(shown) > 5 {
			shown = shown[:5]
		}
		return fmt.Sprintf("Prefect: %d iş havuzu hazır değil (çalışan işçi yok): %s", len(bad), strings.Join(shown, ", ")), ""
	}
	if len(bad) > 0 {
		return "", fmt.Sprintf("%d/%d havuz hazır (%d hazır değil)", active-len(bad), active, len(bad))
	}
	return "", fmt.Sprintf("%d/%d havuz hazır", active, active)
}

func (prefectChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PrefectConfig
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
	do := func(method, path string, body any) (int, []byte, *Result) {
		var rd io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rd = bytes.NewReader(b)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		} else if c.AuthString != "" {
			req.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(c.AuthString)))
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		return resp.StatusCode, b, nil
	}
	authFail := func(code int) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Prefect kimliği reddedildi (HTTP %d): API anahtarı ya da PREFECT_SERVER_API_AUTH_STRING değerini denetleyin", code)}
	}
	code, body, r := do(http.MethodGet, "/health", nil)
	if r != nil {
		return *r
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return authFail(code)
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prefect yönlendirme döndü (HTTP %d): adres API kökü olmalı (ör. http://host:4200/api)", code)}
	case code == http.StatusNotFound && c.APIKey == "":
		return Result{Up: false, PingMs: ping, Message: "Yanıt Prefect API gibi görünmüyor (HTTP 404): adres /api ile bitmeli (ör. http://host:4200/api)"}
	case code == http.StatusNotFound:
		// Prefect Cloud çalışma alanı adresinde /health yok; havuz/akış uçları denetler.
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prefect sağlık ucu yanıt vermedi (HTTP %d)", code)}
	default:
		if strings.TrimSpace(string(body)) != "true" {
			return Result{Up: false, PingMs: ping, Message: "Prefect sağlık yanıtı beklenen gibi değil"}
		}
	}
	var parts []string
	if c.CheckPools {
		code, body, r = do(http.MethodPost, "/work_pools/filter", map[string]any{"limit": 200})
		if r != nil {
			return *r
		}
		ping = time.Since(start).Milliseconds()
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return authFail(code)
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prefect iş havuzları alınamadı (HTTP %d)", code)}
		}
		var pools []prefectPool
		if err := json.Unmarshal(body, &pools); err != nil {
			return Result{Up: false, PingMs: ping, Message: "Prefect iş havuzu yanıtı okunamadı"}
		}
		msg, part := prefectPoolsVerdict(c, pools)
		if msg != "" {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
		parts = append(parts, part)
	}
	if c.CheckLate {
		q := map[string]any{"flow_runs": map[string]any{"state": map[string]any{"name": map[string]any{"any_": []string{"Late"}}}}}
		code, body, r = do(http.MethodPost, "/flow_runs/count", q)
		if r != nil {
			return *r
		}
		ping = time.Since(start).Milliseconds()
		if code == http.StatusUnauthorized || code == http.StatusForbidden {
			return authFail(code)
		}
		if code != http.StatusOK {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prefect akış sayısı alınamadı (HTTP %d)", code)}
		}
		var n int
		if err := json.Unmarshal(body, &n); err != nil {
			return Result{Up: false, PingMs: ping, Message: "Prefect akış sayısı yanıtı okunamadı"}
		}
		if n > c.MaxLate {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prefect: %d akış gecikmede (Late, sınır %d)", n, c.MaxLate)}
		}
		parts = append(parts, fmt.Sprintf("%d geciken akış", n))
	}
	msg := "Prefect API sağlıklı"
	if len(parts) > 0 {
		msg += ": " + strings.Join(parts, ", ")
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
