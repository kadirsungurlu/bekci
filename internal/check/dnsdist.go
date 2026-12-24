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

// dnsdist izleyicisi. Web sunucusunda (varsayılan 8083) GET
// /api/v1/servers/localhost X-API-Key ile okunur; arka uç sunuculardan
// durumu down/DOWN olanların sayısı max_down sınırını aşarsa down. pool
// girilirse yalnız o havuzdaki sunucular sayılır (varsayılan havuz "").

type DnsdistConfig struct {
	URL       string `json:"url"`               // ör. http://10.0.0.5:8083
	APIKey    string `json:"api_key,omitempty"` // webserver api-key
	Pool      string `json:"pool,omitempty"`
	MaxDown   int    `json:"max_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type dnsdistChecker struct{}

func init() { Register("dnsdist", dnsdistChecker{}) }

func (dnsdistChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DnsdistConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("dnsdist adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("dnsdist adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("dnsdist API anahtarı gerekli")
	}
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("dnsdist API anahtarı geçersiz")
	}
	c.Pool = strings.TrimSpace(c.Pool)
	if len(c.Pool) > 200 {
		return nil, invalid("dnsdist havuz adı çok uzun")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("En çok çalışmayan sunucu 0-10000 olmalı")
	}
	return encode(c), nil
}

func (dnsdistChecker) Target(raw json.RawMessage) string {
	var c DnsdistConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type dnsdistServers struct {
	DaemonType string `json:"daemon_type"`
	Version    string `json:"version"`
	Servers    *[]struct {
		Name    string   `json:"name"`
		Address string   `json:"address"`
		State   string   `json:"state"`
		Pools   []string `json:"pools"`
	} `json:"servers"`
}

// dnsdistVerdict yanıtı değerlendirir (saf). İleti ve up döner.
func dnsdistVerdict(c DnsdistConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("dnsdist API anahtarı reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return false, "dnsdist API ucu bulunamadı (HTTP 404): webserver ve api-key ayarını denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("dnsdist yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("dnsdist yanıtı HTTP %d", code)
	}
	var s dnsdistServers
	if err := json.Unmarshal(body, &s); err != nil || s.Servers == nil {
		return false, "dnsdist yanıtı okunamadı"
	}
	total := 0
	var downNames []string
	for _, sv := range *s.Servers {
		if c.Pool != "" {
			in := false
			for _, p := range sv.Pools {
				if p == c.Pool {
					in = true
					break
				}
			}
			if !in {
				continue
			}
		}
		total++
		if strings.EqualFold(sv.State, "down") {
			n := sv.Name
			if n == "" {
				n = sv.Address
			}
			downNames = append(downNames, truncate(n, 60))
		}
	}
	if c.Pool != "" && total == 0 {
		return false, fmt.Sprintf("dnsdist havuzunda sunucu yok: %s", truncate(c.Pool, 60))
	}
	// Arka uç yoksa dnsdist hiçbir sorguyu iletemez: boş ya da yüklenmemiş ayar.
	if total == 0 {
		return false, "dnsdist'te tanımlı arka uç sunucu yok"
	}
	if len(downNames) > c.MaxDown {
		list := downNames
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("dnsdist: %d/%d sunucu çalışmıyor: %s", len(downNames), total, strings.Join(list, ", "))
	}
	msg := fmt.Sprintf("dnsdist çalışıyor: %d sunucu", total)
	if len(downNames) > 0 {
		msg = fmt.Sprintf("dnsdist çalışıyor: %d sunucu, %d çalışmıyor", total, len(downNames))
	}
	if v := strings.TrimSpace(s.Version); v != "" {
		msg += " (" + truncate(v, 30) + ")"
	}
	return true, msg
}

func (dnsdistChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DnsdistConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/servers/localhost", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("X-API-Key", c.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := dnsdistVerdict(c, resp.StatusCode, body)
	return Result{Up: up, PingMs: ping, Message: msg}
}
