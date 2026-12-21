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

// Immich izleyicisi. Kimliksiz GET /api/server/ping {"res":"pong"} değilse
// down. API anahtarı (yönetici, job.read izni) verilirse GET /api/jobs ile
// her kuyruğun başarısız iş sayısı toplanır; toplam max_failed sınırını
// aşarsa down, en çok başarısız iş olan ilk 5 kuyruk iletide. Bekleyen ve
// çalışan işler iletide sayılır. queues (virgülle, sonda * önek) kuyruk adına
// uyar; uyan kuyruk yoksa down. Sürüm /api/server/version. Yalnız okuma;
// yönlendirme izlenmez, anahtar iletiye girmez.

type ImmichConfig struct {
	URL       string `json:"url"`
	APIKey    string `json:"api_key,omitempty"`
	Queues    string `json:"queues,omitempty"`
	MaxFailed int    `json:"max_failed"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type immichChecker struct{}

func init() { Register("immich", immichChecker{}) }

func (immichChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ImmichConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/server/ping")
	c.URL = strings.TrimSuffix(c.URL, "/api")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Immich adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Immich adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t") {
		return nil, invalid("Immich API anahtarı geçersiz")
	}
	parts := argocdList(c.Queues)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Immich kuyruk süzgeci çok uzun")
	}
	c.Queues = strings.Join(parts, ",")
	if c.Queues != "" && c.APIKey == "" {
		return nil, invalid("Immich kuyruk süzgeci için API anahtarı gerekli")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 1000000 {
		return nil, invalid("En çok başarısız iş 0-1000000 olmalı")
	}
	return encode(c), nil
}

func (immichChecker) Target(raw json.RawMessage) string {
	var c ImmichConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// immichPing /api/server/ping yanıtını değerlendirir (saf).
func immichPing(code int, body []byte) (bool, string) {
	var p struct {
		Res string `json:"res"`
	}
	switch {
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Immich yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Immich ping ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code != http.StatusOK:
		return false, fmt.Sprintf("Immich yanıtı HTTP %d", code)
	case json.Unmarshal(body, &p) != nil || p.Res != "pong":
		return false, "Immich yanıtı okunamadı: adres Immich değil olabilir"
	}
	return true, ""
}

// immichVersion /api/server/version yanıtından sürümü çıkarır (saf).
func immichVersion(code int, body []byte) string {
	var v struct {
		Major *int `json:"major"`
		Minor int  `json:"minor"`
		Patch int  `json:"patch"`
	}
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.Major == nil {
		return ""
	}
	return fmt.Sprintf("%d.%d.%d", *v.Major, v.Minor, v.Patch)
}

// immichJobsVerdict /api/jobs yanıtını değerlendirir (saf).
func immichJobsVerdict(c ImmichConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized:
		return false, "Immich API anahtarı reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return false, "Immich API anahtarının yetkisi yok (HTTP 403): yönetici hesabının job.read izinli anahtarı gerekli"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Immich yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Immich iş API'si HTTP %d", code)
	}
	var queues map[string]struct {
		JobCounts *struct {
			Active  int `json:"active"`
			Failed  int `json:"failed"`
			Waiting int `json:"waiting"`
			Delayed int `json:"delayed"`
		} `json:"jobCounts"`
	}
	if json.Unmarshal(body, &queues) != nil || len(queues) == 0 {
		return false, "Immich iş yanıtı okunamadı"
	}
	var names []string
	if c.Queues != "" {
		names = strings.Split(c.Queues, ",")
	}
	type qf struct {
		name   string
		failed int
	}
	var bad []qf
	total, failed, waiting, active := 0, 0, 0, 0
	for name, q := range queues {
		if q.JobCounts == nil {
			continue
		}
		if names != nil && !netbirdMatch(names, name) {
			continue
		}
		total++
		failed += q.JobCounts.Failed
		waiting += q.JobCounts.Waiting + q.JobCounts.Delayed
		active += q.JobCounts.Active
		if q.JobCounts.Failed > 0 {
			bad = append(bad, qf{truncate(name, 60), q.JobCounts.Failed})
		}
	}
	if total == 0 {
		if names != nil {
			return false, "Immich: süzgece uyan kuyruk yok"
		}
		return false, "Immich iş yanıtı okunamadı"
	}
	if failed > c.MaxFailed {
		sort.Slice(bad, func(i, j int) bool {
			if bad[i].failed != bad[j].failed {
				return bad[i].failed > bad[j].failed
			}
			return bad[i].name < bad[j].name
		})
		if len(bad) > 5 {
			bad = bad[:5]
		}
		list := make([]string, len(bad))
		for i, b := range bad {
			list[i] = fmt.Sprintf("%s (%d)", b.name, b.failed)
		}
		return false, fmt.Sprintf("Immich: %d başarısız iş: %s", failed, strings.Join(list, ", "))
	}
	return true, fmt.Sprintf("Immich çalışıyor: %d kuyruk, %d çalışan, %d bekleyen, %d başarısız iş", total, active, waiting, failed)
}

func (immichChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ImmichConfig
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
			req.Header.Set("x-api-key", c.APIKey)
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
	code, body, err := get("/api/server/ping", false)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	if ok, msg := immichPing(code, body); !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	msg := "Immich çalışıyor"
	if c.APIKey != "" {
		code, body, err = get("/api/jobs", true)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		var ok bool
		if ok, msg = immichJobsVerdict(c, code, body); !ok {
			return Result{Up: false, PingMs: ping, Message: msg}
		}
	}
	if code, body, err = get("/api/server/version", true); err == nil {
		if v := immichVersion(code, body); v != "" {
			msg += "; " + fmt.Sprintf("Immich sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
