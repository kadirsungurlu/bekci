package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Technitium DNS Server izleyicisi. API belirteci ?token= ile gider.
// GET /api/dashboard/stats/get?type=LastHour son bir saatin sorgu
// sayılarını verir: ServerFailure oranı max_fail_pct (5, 0 kapalı) sınırını
// aşarsa down (oran en az technitiumMinQueries sorguda hesaplanır). Sürüm
// /api/user/session/get yanıtının info.version alanından (hata yok sayılır).
// max_blocklist_age_h > 0 ise /api/settings/get okunur: blok listesi adresi
// varsa son güncelleme (blockListNextUpdatedOn - blockListUpdateIntervalHours)
// bu yaştan eskiyse down. Yalnız okuma; yönlendirme izlenmez, belirteç
// iletiye girmez (url.Error adresi atılır).

type TechnitiumConfig struct {
	URL              string `json:"url"`
	Token            string `json:"token"`
	MaxFailPct       int    `json:"max_fail_pct"`
	MaxBlocklistAgeH int    `json:"max_blocklist_age_h"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

const technitiumMinQueries = 20

type technitiumChecker struct{}

func init() { Register("technitium", technitiumChecker{}) }

func (technitiumChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := TechnitiumConfig{MaxFailPct: -1}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api"), "/")
	if c.URL == "" {
		return nil, invalid("Technitium adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Technitium adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Technitium API belirteci gerekli")
	}
	if len(c.Token) > 512 || strings.ContainsAny(c.Token, "\r\n ") {
		return nil, invalid("Technitium API belirteci geçersiz")
	}
	if c.MaxFailPct == -1 {
		c.MaxFailPct = 5
	}
	if c.MaxFailPct < 0 || c.MaxFailPct > 100 {
		return nil, invalid("Technitium hata oranı sınırı 0-100 olmalı")
	}
	if c.MaxBlocklistAgeH < 0 || c.MaxBlocklistAgeH > 24*365 {
		return nil, invalid("Technitium blok listesi yaşı sınırı 0-8760 saat olmalı")
	}
	return encode(c), nil
}

func (technitiumChecker) Target(raw json.RawMessage) string {
	var c TechnitiumConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// technitiumEnvelope tüm API yanıtlarının ortak kabuğu.
type technitiumEnvelope struct {
	Status       string          `json:"status"`
	ErrorMessage string          `json:"errorMessage"`
	Response     json.RawMessage `json:"response"`
	Info         struct {
		Version string `json:"version"`
	} `json:"info"`
}

// technitiumOpen HTTP durumunu ve API kabuğunu denetler; sorun varsa ileti döner.
func technitiumOpen(code int, body []byte) (technitiumEnvelope, string) {
	var e technitiumEnvelope
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return e, fmt.Sprintf("Technitium isteği reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return e, "Technitium API ucu bulunamadı (HTTP 404): adres web konsolu (5380) olmalı"
	case code >= 300 && code < 400:
		return e, fmt.Sprintf("Technitium yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return e, fmt.Sprintf("Technitium yanıtı HTTP %d", code)
	}
	if json.Unmarshal(body, &e) != nil || e.Status == "" {
		return e, "Technitium yanıtı okunamadı: adres Technitium DNS değil olabilir"
	}
	switch strings.ToLower(e.Status) {
	case "ok":
		return e, ""
	case "invalid-token":
		return e, "Technitium API belirtecini reddetti: belirteç geçersiz ya da oturum süresi dolmuş"
	default:
		if m := strings.TrimSpace(e.ErrorMessage); m != "" && !strings.Contains(strings.ToLower(m), "token") {
			return e, fmt.Sprintf("Technitium hatası: %s", truncate(m, 160))
		}
		return e, "Technitium API hata döndü (izin yetersiz olabilir)"
	}
}

type technitiumStats struct {
	Stats struct {
		TotalQueries       int64 `json:"totalQueries"`
		TotalServerFailure int64 `json:"totalServerFailure"`
		TotalBlocked       int64 `json:"totalBlocked"`
	} `json:"stats"`
}

type technitiumSettings struct {
	Version                      string   `json:"version"`
	BlockListURLs                []string `json:"blockListUrls"`
	BlockListUpdateIntervalHours float64  `json:"blockListUpdateIntervalHours"`
	BlockListNextUpdatedOn       string   `json:"blockListNextUpdatedOn"`
}

// technitiumEvalStats istatistik yanıtını değerlendirir (saf).
func technitiumEvalStats(c TechnitiumConfig, code int, body []byte) (bool, string, int64) {
	e, msg := technitiumOpen(code, body)
	if msg != "" {
		return false, msg, 0
	}
	var s technitiumStats
	if json.Unmarshal(e.Response, &s) != nil {
		return false, "Technitium istatistikleri okunamadı", 0
	}
	q, f := s.Stats.TotalQueries, s.Stats.TotalServerFailure
	if q >= technitiumMinQueries {
		pct := float64(f) * 100 / float64(q)
		if c.MaxFailPct > 0 && pct > float64(c.MaxFailPct) {
			return false, fmt.Sprintf("Technitium son 1 saatte %d/%d sorguda sunucu hatası verdi (%%%.1f, sınır %%%d)", f, q, pct, c.MaxFailPct), q
		}
		return true, fmt.Sprintf("Technitium çalışıyor: son 1 saatte %d sorgu, %%%.1f sunucu hatası, %d engellendi", q, pct, s.Stats.TotalBlocked), q
	}
	return true, fmt.Sprintf("Technitium çalışıyor: son 1 saatte %d sorgu (oran için az)", q), q
}

// technitiumEvalBlocklist ayar yanıtından blok listesi yaşını değerlendirir (saf).
// İkinci dönüş iletiye eklenecek parça, üçüncüsü sürüm.
func technitiumEvalBlocklist(c TechnitiumConfig, code int, body []byte, now time.Time) (bool, string, string) {
	e, msg := technitiumOpen(code, body)
	if msg != "" {
		return false, fmt.Sprintf("Technitium ayarları okunamadı: %s", msg), ""
	}
	var s technitiumSettings
	if json.Unmarshal(e.Response, &s) != nil {
		return false, "Technitium ayarları okunamadı", ""
	}
	ver := truncate(strings.TrimSpace(s.Version), 40)
	if len(s.BlockListURLs) == 0 {
		return true, "Blok listesi tanımlı değil", ver
	}
	next, err := time.Parse(time.RFC3339, strings.TrimSpace(s.BlockListNextUpdatedOn))
	if err != nil || s.BlockListUpdateIntervalHours <= 0 {
		return true, "Blok listesi güncelleme zamanı okunamadı", ver
	}
	last := next.Add(-time.Duration(s.BlockListUpdateIntervalHours * float64(time.Hour)))
	age := int(now.Sub(last).Hours())
	if age < 0 {
		age = 0
	}
	if age > c.MaxBlocklistAgeH {
		return false, fmt.Sprintf("Technitium blok listesi %d saattir güncellenmedi (sınır %d saat)", age, c.MaxBlocklistAgeH), ver
	}
	return true, fmt.Sprintf("Blok listesi %d saat önce güncellendi", age), ver
}

func technitiumGet(ctx context.Context, client *http.Client, c TechnitiumConfig, path string, q url.Values) (int, []byte, error) {
	if q == nil {
		q = url.Values{}
	}
	q.Set("token", c.Token)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path+"?"+q.Encode(), nil)
	if err != nil {
		return 0, nil, errors.New("Technitium isteği oluşturulamadı")
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		// url.Error adresi (belirteçle) içerir; iletiye yalnız iç hata girer.
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return 0, nil, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	return resp.StatusCode, body, nil
}

func (technitiumChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TechnitiumConfig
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
	code, body, err := technitiumGet(ctx, client, c, "/api/dashboard/stats/get", url.Values{"type": {"LastHour"}})
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	ok, msg, _ := technitiumEvalStats(c, code, body)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	parts := []string{msg}
	version := ""
	if c.MaxBlocklistAgeH > 0 {
		code, body, err := technitiumGet(ctx, client, c, "/api/settings/get", nil)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Technitium ayarları okunamadı: %s", describeErr(ctx, err))}
		}
		bok, bmsg, ver := technitiumEvalBlocklist(c, code, body, time.Now())
		if !bok {
			return Result{Up: false, PingMs: ping, Message: bmsg}
		}
		parts = append(parts, bmsg)
		version = ver
	}
	if version == "" {
		if code, body, err := technitiumGet(ctx, client, c, "/api/user/session/get", nil); err == nil {
			if e, m := technitiumOpen(code, body); m == "" {
				version = truncate(strings.TrimSpace(e.Info.Version), 40)
			}
		}
	}
	if version != "" {
		parts = append(parts, fmt.Sprintf("Technitium sürümü %s", version))
	}
	return Result{Up: true, PingMs: ping, Message: strings.Join(parts, "; ")}
}
