package check

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Watchtower izleyicisi. HTTP API'nin GET <adres>/v1/metrics ucu Bearer
// belirteciyle (WATCHTOWER_HTTP_API_TOKEN) okunur; Prometheus metninden
// watchtower_containers_scanned/_updated/_failed (son tarama) ve
// watchtower_scans_total alınır. Son taramada başarısız konteyner sayısı
// max_failed değerini aşarsa down. max_age_h > 0 iken tarama sayacı bu
// süre boyunca artmazsa (panel belleğinde önceki değer) bayat sayılır, down.
// Yalnız okuma; yönlendirme izlenmez, belirteç iletiye girmez.

type WatchtowerConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token"`
	MaxFailed int    `json:"max_failed"`
	MaxAgeH   int    `json:"max_age_h"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type watchtowerChecker struct{}

func init() { Register("watchtower", watchtowerChecker{}) }

func (watchtowerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WatchtowerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// /v1/update gibi başka bir API yolu verildiyse metrik ucuna çevrilir.
	given := panoKoku(c.URL)
	c.URL = panoKoku(c.URL, "v1")
	hadV1 := c.URL != given
	if c.URL == "" {
		return nil, invalid("Watchtower adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Watchtower adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	path := strings.TrimRight(u.Path, "/")
	// Yalnız sunucu adresi verildiyse metrik yolu eklenir.
	if path == "" || hadV1 {
		path += "/v1/metrics"
	}
	u.Path, u.RawPath = path, ""
	c.URL = u.String()
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Watchtower API belirteci gerekli")
	}
	if len(c.Token) > 1024 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Watchtower API belirteci geçersiz")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("Watchtower sınırı 0-100000 olmalı")
	}
	if c.MaxAgeH < 0 || c.MaxAgeH > 8760 {
		return nil, invalid("Watchtower tarama yaşı 0-8760 saat olmalı")
	}
	return encode(c), nil
}

func (watchtowerChecker) Target(raw json.RawMessage) string {
	var c WatchtowerConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type wtMetrics struct {
	scanned, updated, failed, scans float64
	skipped                         float64 // yalnız nickfedor çatalı verir
	hasScans                        bool
}

// parseWatchtower Prometheus metninden Watchtower sayaçlarını okur (saf).
func parseWatchtower(body []byte) wtMetrics {
	var m wtMetrics
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" || line[0] == '#' {
			continue
		}
		name, _, v, ok := promSample(line)
		if !ok {
			continue
		}
		switch name {
		case "watchtower_containers_scanned":
			m.scanned = v
		case "watchtower_containers_updated":
			m.updated = v
		case "watchtower_containers_failed":
			m.failed = v
		case "watchtower_containers_skipped":
			m.skipped = v
		case "watchtower_scans_total":
			m.scans, m.hasScans = v, true
		}
	}
	return m
}

// watchtowerSeen adres başına son görülen tarama sayacı ve değiştiği an (bellekte).
var (
	watchtowerMu   sync.Mutex
	watchtowerSeen = map[string]wtSeen{}
	watchtowerNow  = time.Now
)

type wtSeen struct {
	scans float64
	at    time.Time
}

// watchtowerAge tarama sayacının en son ne zaman değiştiğini döner.
func watchtowerAge(key string, scans float64) time.Duration {
	now := watchtowerNow()
	watchtowerMu.Lock()
	defer watchtowerMu.Unlock()
	s, ok := watchtowerSeen[key]
	if !ok || s.scans != scans {
		s = wtSeen{scans: scans, at: now}
		watchtowerSeen[key] = s
	}
	return now.Sub(s.at)
}

// watchtowerVerdict metrikleri değerlendirir (saf).
func watchtowerVerdict(c WatchtowerConfig, m wtMetrics, age time.Duration) (bool, string) {
	if c.MaxAgeH > 0 && age > time.Duration(c.MaxAgeH)*time.Hour {
		return false, fmt.Sprintf("Watchtower: %d saattir yeni tarama yok (sınır %d sa, toplam %d tarama)", int(age.Hours()), c.MaxAgeH, int64(m.scans))
	}
	if m.scans == 0 {
		return true, "Watchtower: henüz tarama yapılmadı"
	}
	if int64(m.failed) > int64(c.MaxFailed) {
		return false, fmt.Sprintf("Watchtower: son taramada %d konteyner güncellenemedi (%d tarandı, %d güncellendi)", int64(m.failed), int64(m.scanned), int64(m.updated))
	}
	if m.skipped > 0 {
		return true, fmt.Sprintf("Watchtower: son taramada %d konteyner tarandı, %d güncellendi, %d başarısız, %d atlandı (toplam %d tarama)", int64(m.scanned), int64(m.updated), int64(m.failed), int64(m.skipped), int64(m.scans))
	}
	return true, fmt.Sprintf("Watchtower: son taramada %d konteyner tarandı, %d güncellendi, %d başarısız (toplam %d tarama)", int64(m.scanned), int64(m.updated), int64(m.failed), int64(m.scans))
}

func (watchtowerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WatchtowerConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL, nil)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	req.Header.Set("Authorization", "Bearer "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	switch {
	case resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden:
		return fail(fmt.Sprintf("Watchtower erişimi reddetti (HTTP %d): API belirtecini denetleyin", resp.StatusCode))
	case resp.StatusCode == http.StatusNotFound:
		return fail("Watchtower metrik ucu bulunamadı (HTTP 404): Watchtower --http-api-metrics ile çalışmalı")
	case resp.StatusCode >= 300 && resp.StatusCode < 400:
		return fail(fmt.Sprintf("Watchtower yönlendirdi (HTTP %d): adresi denetleyin", resp.StatusCode))
	case resp.StatusCode != http.StatusOK:
		return fail(fmt.Sprintf("Watchtower yanıtı HTTP %d", resp.StatusCode))
	}
	m := parseWatchtower(b)
	if !m.hasScans {
		return fail("Watchtower yanıtı okunamadı: adres Watchtower metrik ucu değil olabilir")
	}
	up, msg := watchtowerVerdict(c, m, watchtowerAge(c.URL, m.scans))
	r := fail(msg)
	r.Up = up
	return r
}
