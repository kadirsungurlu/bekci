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

// Emby izleyicisi. Kimliksiz GET /emby/System/Info/Public 200 ve sürümlü
// JSON değilse down. API anahtarı verilirse (Ayarlar > Gelişmiş > API
// anahtarları, X-Emby-Token) GET /emby/System/Info sürüm ve bekleyen
// yeniden başlatma (restart_down ile down), GET /emby/ScheduledTasks son
// çalışması Failed/Aborted olan görev sayısı max_failed sınırını aşarsa
// down, ilk 5 ad iletide. tasks (virgülle, sonda * önek) görev adına ya da
// anahtarına uyar (gizli görevler dahil); uyan görev yoksa down. Yalnız okuma; yönlendirme
// izlenmez, anahtar iletiye girmez.

type EmbyConfig struct {
	URL         string `json:"url"`
	APIKey      string `json:"api_key,omitempty"`
	Tasks       string `json:"tasks,omitempty"`
	MaxFailed   int    `json:"max_failed"`
	RestartDown bool   `json:"restart_down,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type embyChecker struct{}

func init() { Register("emby", embyChecker{}) }

func (embyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EmbyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(panoAdresi(c.URL, "/web/index.html", "/web"), "/emby")
	if c.URL == "" {
		return nil, invalid("Emby adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Emby adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t\"") {
		return nil, invalid("Emby API anahtarı geçersiz")
	}
	parts := argocdList(c.Tasks)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Emby görev süzgeci çok uzun")
	}
	c.Tasks = strings.Join(parts, ",")
	if c.Tasks != "" && c.APIKey == "" {
		return nil, invalid("Emby görev süzgeci için API anahtarı gerekli")
	}
	if c.RestartDown && c.APIKey == "" {
		return nil, invalid("Emby yeniden başlatma denetimi için API anahtarı gerekli")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("En çok başarısız görev 0-10000 olmalı")
	}
	return encode(c), nil
}

func (embyChecker) Target(raw json.RawMessage) string {
	var c EmbyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// embyPublic kimliksiz /emby/System/Info/Public yanıtını değerlendirir (saf).
func embyPublic(code int, body []byte) (jellyfinInfo, string) {
	switch {
	case code >= 300 && code < 400:
		return jellyfinInfo{}, fmt.Sprintf("Emby yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return jellyfinInfo{}, "Emby bilgi ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code != http.StatusOK:
		return jellyfinInfo{}, fmt.Sprintf("Emby yanıtı HTTP %d", code)
	}
	i, ok := jellyfinInfoOf(code, body)
	if !ok {
		return jellyfinInfo{}, "Emby yanıtı okunamadı: adres Emby değil olabilir"
	}
	return i, ""
}

// embyAuthErr kimlikli uç hata kodunu iletiye çevirir.
func embyAuthErr(code int) string {
	switch {
	case code == http.StatusUnauthorized:
		return "Emby API anahtarı reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return "Emby API anahtarının yetkisi yok (HTTP 403)"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Emby yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Emby API'si HTTP %d", code)
}

// embyTasksVerdict /emby/ScheduledTasks yanıtını değerlendirir (saf).
func embyTasksVerdict(c EmbyConfig, body []byte) (bool, string) {
	var tasks []struct {
		Name                string `json:"Name"`
		Key                 string `json:"Key"`
		State               string `json:"State"`
		LastExecutionResult *struct {
			Status string `json:"Status"`
		} `json:"LastExecutionResult"`
	}
	if json.Unmarshal(body, &tasks) != nil {
		return false, "Emby görev yanıtı okunamadı"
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
			return false, "Emby: süzgece uyan görev yok"
		}
		return false, "Emby görev yanıtı okunamadı"
	}
	if len(bad) > c.MaxFailed {
		sort.Strings(bad)
		n := len(bad)
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return false, fmt.Sprintf("Emby: %d görev başarısız: %s", n, strings.Join(bad, ", "))
	}
	return true, fmt.Sprintf("Emby çalışıyor: %d görev, %d çalışan, %d başarısız", total, running, len(bad))
}

func (embyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EmbyConfig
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
			req.Header.Set("X-Emby-Token", c.APIKey)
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
	code, body, err := get("/emby/System/Info/Public", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	pub, emsg := embyPublic(code, body)
	if emsg != "" {
		return Result{Up: false, PingMs: ping, Message: emsg}
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if c.APIKey == "" {
		return Result{Up: true, PingMs: ping, Message: "Emby çalışıyor" + "; " + fmt.Sprintf("Emby sürümü %s", pub.Version)}
	}
	code, body, err = get("/emby/System/Info", true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(embyAuthErr(code))
	}
	info, ok := jellyfinInfoOf(code, body)
	if !ok {
		return fail("Emby sistem bilgisi okunamadı")
	}
	if info.HasPendingRestart && c.RestartDown {
		return fail("Emby yeniden başlatma bekliyor")
	}
	// Gizli görevler (sunucu yedeği, eklenti güncelleme) yalnız adıyla istenince sayılır.
	tasksPath := "/emby/ScheduledTasks?IsHidden=false"
	if c.Tasks != "" {
		tasksPath = "/emby/ScheduledTasks"
	}
	code, body, err = get(tasksPath, true)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(embyAuthErr(code))
	}
	up, msg := embyTasksVerdict(c, body)
	if !up {
		return fail(msg)
	}
	if info.HasPendingRestart {
		msg += "; " + "Emby yeniden başlatma bekliyor"
	}
	msg += "; " + fmt.Sprintf("Emby sürümü %s", info.Version)
	return Result{Up: true, PingMs: ping, Message: msg}
}
