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

// Speedtest Tracker izleyicisi (1.x API). GET /api/v1/results/latest Bearer
// API belirteciyle okunur. Son ölçüm hiç yoksa, durumu failed ise ya da
// created_at max_age_h saatten eskiyse down; indirme/yükleme Mbps
// (download_bits, yoksa download x 8) min_download_mbps/min_upload_mbps
// altında ya da ping max_ping_ms üstündeyse down (0 = kapalı). Son kayıt henüz
// bitmemişse (waiting, running, skipped ...) son bitmiş kayıt değerlendirilir:
// kuyruk işçisi durunca kayıtlar hep "waiting" kalır. Yalnız okuma;
// yönlendirme izlenmez, belirteç iletiye girmez.

type SpeedtestConfig struct {
	URL         string `json:"url"`
	Token       string `json:"token"`
	MinDownMbps int    `json:"min_download_mbps"`
	MinUpMbps   int    `json:"min_upload_mbps"`
	MaxPingMs   int    `json:"max_ping_ms"`
	MaxAgeH     int    `json:"max_age_h"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type speedtestChecker struct{}

func init() { Register("speedtest", speedtestChecker{}) }

// speedtestNow testte sabitlenir.
var speedtestNow = time.Now

func (speedtestChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SpeedtestConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "admin", "api")
	if c.URL == "" {
		return nil, invalid("Speedtest Tracker adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Speedtest Tracker adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Speedtest Tracker API belirteci gerekli")
	}
	if len(c.Token) > 1024 || strings.ContainsAny(c.Token, " \r\n\t") {
		return nil, invalid("Speedtest Tracker API belirteci geçersiz")
	}
	if c.MinDownMbps < 0 || c.MinDownMbps > 100000 || c.MinUpMbps < 0 || c.MinUpMbps > 100000 {
		return nil, invalid("En az hız 0-100000 Mbps olmalı")
	}
	if c.MaxPingMs < 0 || c.MaxPingMs > 60000 {
		return nil, invalid("En çok ping 0-60000 ms olmalı")
	}
	if c.MaxAgeH == 0 {
		c.MaxAgeH = 24
	}
	if c.MaxAgeH < 1 || c.MaxAgeH > 8760 {
		return nil, invalid("En çok yaş 1-8760 saat olmalı")
	}
	return encode(c), nil
}

func (speedtestChecker) Target(raw json.RawMessage) string {
	var c SpeedtestConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func speedtestStatus(code int) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Speedtest Tracker belirteci reddetti (HTTP %d): results:read yetkili API belirteci girin", code)
	case code >= 300 && code < 400:
		return fmt.Sprintf("Speedtest Tracker yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return "Speedtest Tracker sonucu bulunamadı (HTTP 404): henüz ölçüm yok ya da sürüm 1.0 öncesi"
	}
	return fmt.Sprintf("Speedtest Tracker yanıtı HTTP %d", code)
}

const speedtestUnreadable = "Speedtest Tracker yanıtı okunamadı: adres Speedtest Tracker 1.x değil olabilir"

type speedtestResult struct {
	Ping         *float64 `json:"ping"`
	Download     *float64 `json:"download"`
	Upload       *float64 `json:"upload"`
	DownloadBits *float64 `json:"download_bits"`
	UploadBits   *float64 `json:"upload_bits"`
	Status       string   `json:"status"`
	CreatedAt    string   `json:"created_at"`
	// Ölçüm aracının ham çıktısı; biçimi servise göre değişir, boşken [] olabilir.
	Raw json.RawMessage `json:"data"`
}

// at ölçüm anı: created_at APP_TIMEZONE saatiyle ve dilimsiz yazılır, bu yüzden
// ham çıktıdaki dilimli timestamp varsa o kullanılır.
func (r speedtestResult) at() time.Time {
	var d struct {
		Timestamp string `json:"timestamp"`
	}
	if json.Unmarshal(r.Raw, &d) == nil {
		if t, err := time.Parse(time.RFC3339Nano, d.Timestamp); err == nil {
			return t
		}
	}
	return speedtestTime(r.CreatedAt)
}

// pending ölçüm bitmedi (started, waiting, running, skipped ...) ve değeri yok.
func (r speedtestResult) pending() bool {
	switch strings.ToLower(strings.TrimSpace(r.Status)) {
	case "", "completed", "failed":
		return false
	}
	return r.DownloadBits == nil && r.Download == nil
}

func speedtestTime(s string) time.Time {
	s = strings.TrimSpace(s)
	for _, f := range []string{time.RFC3339Nano, "2006-01-02 15:04:05", "2006-01-02T15:04:05"} {
		if t, err := time.Parse(f, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// speedtestMbps bit/sn varsa onu, yoksa bayt/sn x 8'i Mbps'e çevirir; -1 = yok.
func speedtestMbps(bits, bytes *float64) float64 {
	switch {
	case bits != nil:
		return *bits / 1e6
	case bytes != nil:
		return *bytes * 8 / 1e6
	}
	return -1
}

// speedtestVerdict son ölçümü değerlendirir (saf).
func speedtestVerdict(c SpeedtestConfig, now time.Time, r speedtestResult) (bool, string) {
	st := strings.ToLower(strings.TrimSpace(r.Status))
	if st == "failed" {
		return false, "Speedtest Tracker: son ölçüm başarısız"
	}
	at := r.at()
	if at.IsZero() {
		return false, speedtestUnreadable
	}
	if age := now.Sub(at); age > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Speedtest Tracker: son ölçüm %d saat önce", int(age.Hours()))
	}
	if r.pending() {
		return true, fmt.Sprintf("Speedtest Tracker: ölçüm sürüyor (%s)", truncate(st, 20))
	}
	down := speedtestMbps(r.DownloadBits, r.Download)
	up := speedtestMbps(r.UploadBits, r.Upload)
	ping := -1.0
	if r.Ping != nil {
		ping = *r.Ping
	}
	if down < 0 || up < 0 {
		return false, speedtestUnreadable
	}
	var bad []string
	if c.MinDownMbps > 0 && down < float64(c.MinDownMbps) {
		bad = append(bad, fmt.Sprintf("indirme %.1f < %d Mbps", down, c.MinDownMbps))
	}
	if c.MinUpMbps > 0 && up < float64(c.MinUpMbps) {
		bad = append(bad, fmt.Sprintf("yükleme %.1f < %d Mbps", up, c.MinUpMbps))
	}
	if c.MaxPingMs > 0 && ping > float64(c.MaxPingMs) {
		bad = append(bad, fmt.Sprintf("ping %.0f > %d ms", ping, c.MaxPingMs))
	}
	if len(bad) > 0 {
		return false, "Speedtest Tracker sınır dışı: " + strings.Join(bad, "; ")
	}
	if ping < 0 {
		return true, fmt.Sprintf("Speedtest Tracker: indirme %.1f Mbps, yükleme %.1f Mbps", down, up)
	}
	return true, fmt.Sprintf("Speedtest Tracker: indirme %.1f Mbps, yükleme %.1f Mbps, ping %.0f ms", down, up, ping)
}

func (speedtestChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SpeedtestConfig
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
	fail := func(m string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	get := func(path string) (*http.Response, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return nil, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Bearer "+c.Token)
		resp, err := client.Do(req)
		if err != nil {
			return nil, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp, body, nil
	}
	resp, body, err := get("/api/v1/results/latest")
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if resp.StatusCode != http.StatusOK {
		return fail(speedtestStatus(resp.StatusCode))
	}
	var env struct {
		Data *speedtestResult `json:"data"`
	}
	if !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json") || json.Unmarshal(body, &env) != nil || env.Data == nil {
		return fail(speedtestUnreadable)
	}
	last := *env.Data
	if last.pending() {
		// Liste okunamazsa ya da bitmiş ölçüm yoksa süren kayıt değerlendirilir.
		q := url.Values{"filter[status]": {"completed,failed"}, "sort": {"-created_at"}, "page[size]": {"1"}}
		if resp, body, err := get("/api/v1/results?" + q.Encode()); err == nil && resp.StatusCode == http.StatusOK {
			var list struct {
				Data []speedtestResult `json:"data"`
			}
			if json.Unmarshal(body, &list) == nil && len(list.Data) > 0 && !list.Data[0].pending() {
				last = list.Data[0]
			}
		}
	}
	ok, m := speedtestVerdict(c, speedtestNow(), last)
	r := fail(m)
	r.Up = ok
	return r
}
