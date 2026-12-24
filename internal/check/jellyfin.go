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

// Jellyfin izleyicisi. Kimliksiz GET /health "Healthy" değilse down. API
// anahtarı verilirse (Pano > API anahtarları) GET /System/Info sürüm ve
// bekleyen yeniden başlatma (restart_down ile down), GET /ScheduledTasks
// son çalışması Failed/Aborted olan zamanlanmış görev sayısı max_failed
// sınırını aşarsa down, ilk 5 ad iletide. tasks (virgülle, sonda * önek)
// görev adına ya da anahtarına uyar; uyan görev yoksa down. Anahtarsız
// sürüm /System/Info/Public. Yalnız okuma; yönlendirme izlenmez, anahtar
// iletiye girmez.

type JellyfinConfig struct {
	URL         string `json:"url"`
	APIKey      string `json:"api_key,omitempty"`
	Tasks       string `json:"tasks,omitempty"`
	MaxFailed   int    `json:"max_failed"`
	RestartDown bool   `json:"restart_down,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type jellyfinChecker struct{}

func init() { Register("jellyfin", jellyfinChecker{}) }

func (jellyfinChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c JellyfinConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan pano adresi (/web/#/home, /web/index.html#/dashboard) kabul edilir.
	c.URL = strings.TrimSpace(c.URL)
	if base, _, ok := strings.Cut(c.URL, "#"); ok {
		base = strings.TrimRight(strings.TrimSuffix(base, "index.html"), "/")
		if strings.HasSuffix(base, "/web") {
			c.URL = base
		}
	}
	c.URL = strings.TrimRight(c.URL, "/")
	c.URL = strings.TrimSuffix(c.URL, "/health")
	c.URL = strings.TrimSuffix(c.URL, "/web")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Jellyfin adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Jellyfin adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t\"") {
		return nil, invalid("Jellyfin API anahtarı geçersiz")
	}
	parts := argocdList(c.Tasks)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Jellyfin görev süzgeci çok uzun")
	}
	c.Tasks = strings.Join(parts, ",")
	if c.Tasks != "" && c.APIKey == "" {
		return nil, invalid("Jellyfin görev süzgeci için API anahtarı gerekli")
	}
	if c.RestartDown && c.APIKey == "" {
		return nil, invalid("Jellyfin yeniden başlatma denetimi için API anahtarı gerekli")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("En çok başarısız görev 0-10000 olmalı")
	}
	return encode(c), nil
}

func (jellyfinChecker) Target(raw json.RawMessage) string {
	var c JellyfinConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// jellyfinHealth /health yanıtını değerlendirir (saf).
func jellyfinHealth(code int, body []byte) (bool, string) {
	s := strings.TrimSpace(string(body))
	switch {
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Jellyfin yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Jellyfin sağlık ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code == http.StatusServiceUnavailable && (s == "Unhealthy" || s == "Degraded"):
		return false, fmt.Sprintf("Jellyfin sağlıksız: %s", s)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Jellyfin yanıtı HTTP %d", code)
	case s == "Degraded":
		return false, "Jellyfin sağlıksız: Degraded"
	case s != "Healthy":
		return false, "Jellyfin yanıtı okunamadı: adres Jellyfin değil olabilir"
	}
	return true, ""
}

type jellyfinInfo struct {
	Version           string `json:"Version"`
	ServerName        string `json:"ServerName"`
	HasPendingRestart bool   `json:"HasPendingRestart"`
}

// jellyfinInfoOf /System/Info(/Public) yanıtını okur (saf).
func jellyfinInfoOf(code int, body []byte) (jellyfinInfo, bool) {
	var i jellyfinInfo
	if code != http.StatusOK || json.Unmarshal(body, &i) != nil || i.Version == "" {
		return jellyfinInfo{}, false
	}
	i.Version = truncate(i.Version, 40)
	return i, true
}

// jellyfinAuthErr kimlikli uç hata kodunu iletiye çevirir.
func jellyfinAuthErr(code int) string {
	switch {
	case code == http.StatusUnauthorized:
		return "Jellyfin API anahtarı reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return "Jellyfin API anahtarının yetkisi yok (HTTP 403)"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Jellyfin yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Jellyfin API'si HTTP %d", code)
}

// jellyfinTasksVerdict /ScheduledTasks yanıtını değerlendirir (saf).
func jellyfinTasksVerdict(c JellyfinConfig, body []byte) (bool, string) {
	var tasks []struct {
		Name                string `json:"Name"`
		Key                 string `json:"Key"`
		State               string `json:"State"`
		LastExecutionResult *struct {
			Status string `json:"Status"`
		} `json:"LastExecutionResult"`
	}
	if json.Unmarshal(body, &tasks) != nil {
		return false, "Jellyfin görev yanıtı okunamadı"
	}
	var names []string
	if c.Tasks != "" {
		names = strings.Split(c.Tasks, ",")
	}
	var bad []string
	total, running := 0, 0
	for _, t := range tasks {
		if names != nil && !netbirdMatch(names, t.Name) && !netbirdMatch(names, t.Key) {
			continue
		}
		total++
		if t.State == "Running" {
			running++
		}
		if r := t.LastExecutionResult; r != nil && (r.Status == "Failed" || r.Status == "Aborted") {
			bad = append(bad, truncate(t.Name, 60))
		}
	}
	if total == 0 {
		if names != nil {
			return false, "Jellyfin: süzgece uyan görev yok"
		}
		return false, "Jellyfin görev yanıtı okunamadı"
	}
	if len(bad) > c.MaxFailed {
		sort.Strings(bad)
		n := len(bad)
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return false, fmt.Sprintf("Jellyfin: %d görev başarısız: %s", n, strings.Join(bad, ", "))
	}
	return true, fmt.Sprintf("Jellyfin çalışıyor: %d görev, %d çalışan, %d başarısız", total, running, len(bad))
}

func (jellyfinChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c JellyfinConfig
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
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth && c.APIKey != "" {
			req.Header.Set("Authorization", `MediaBrowser Token="`+c.APIKey+`"`)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/health", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if ok, msg := jellyfinHealth(code, body); !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if c.APIKey == "" {
		msg := "Jellyfin çalışıyor"
		if code, body, err = get("/System/Info/Public", false); err == nil {
			if i, ok := jellyfinInfoOf(code, body); ok {
				msg += "; " + fmt.Sprintf("Jellyfin sürümü %s", i.Version)
			}
		}
		return Result{Up: true, PingMs: ping, Message: msg}
	}
	code, body, err = get("/System/Info", true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(jellyfinAuthErr(code))
	}
	info, ok := jellyfinInfoOf(code, body)
	if !ok {
		return fail("Jellyfin sistem bilgisi okunamadı")
	}
	if info.HasPendingRestart && c.RestartDown {
		return fail("Jellyfin yeniden başlatma bekliyor")
	}
	code, body, err = get("/ScheduledTasks?isHidden=false", true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(jellyfinAuthErr(code))
	}
	up, msg := jellyfinTasksVerdict(c, body)
	if !up {
		return fail(msg)
	}
	if info.HasPendingRestart {
		msg += "; " + "Jellyfin yeniden başlatma bekliyor"
	}
	msg += "; " + fmt.Sprintf("Jellyfin sürümü %s", info.Version)
	return Result{Up: true, PingMs: ping, Message: msg}
}
