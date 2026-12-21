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

// Tailscale izleyicisi. Yönetim API'sinde GET /api/v2/tailnet/{tailnet}/devices
// "Authorization: Bearer <API anahtarı ya da OAuth erişim belirteci>" ile
// okunur. Denetim sunucusuyla bağı olmayan (connectedToControl false ya da alan
// yoksa) ve son görülmesi max_offline_min dakikadan eski cihaz çevrimdışıdır;
// sayı max_offline sınırını aşarsa down, ilk 5 ad iletide. Onaylanmamış ve
// paylaşılmış (isExternal) cihazlar sayılmaz. Anahtar süresi min_key_days
// günden az kalan cihazlar iletiye yazılır; key_down açıksa kesinti sayılır.
// names (sonda * önek) cihaz adına, tags etikete uyar. Yalnız okuma;
// yönlendirme izlenmez, anahtar iletiye girmez.

type TailscaleConfig struct {
	URL           string `json:"url,omitempty"`
	Tailnet       string `json:"tailnet,omitempty"`
	APIKey        string `json:"api_key,omitempty"`
	Names         string `json:"names,omitempty"`
	Tags          string `json:"tags,omitempty"`
	MaxOffline    int    `json:"max_offline"`
	MaxOfflineMin int    `json:"max_offline_min"`
	MinKeyDays    int    `json:"min_key_days"`
	KeyDown       bool   `json:"key_down,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

const tailscaleDefaultURL = "https://api.tailscale.com"

type tailscaleChecker struct{}

func init() { Register("tailscale", tailscaleChecker{}) }

func (tailscaleChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := TailscaleConfig{MaxOfflineMin: 10, MinKeyDays: 7}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if i := strings.Index(c.URL, "/api/v2"); i >= 0 {
		c.URL = c.URL[:i]
	}
	if c.URL == "" {
		c.URL = tailscaleDefaultURL
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Tailscale API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Tailnet = strings.TrimSpace(c.Tailnet)
	if c.Tailnet == "" {
		c.Tailnet = "-"
	}
	if len(c.Tailnet) > 200 || strings.ContainsAny(c.Tailnet, "/?#% \t\r\n") {
		return nil, invalid("Tailscale tailnet adı geçersiz")
	}
	c.APIKey = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.APIKey), "Bearer "))
	if c.APIKey == "" {
		return nil, invalid("Tailscale API anahtarı gerekli")
	}
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t") {
		return nil, invalid("Tailscale API anahtarı geçersiz")
	}
	for _, f := range []*string{&c.Names, &c.Tags} {
		parts := argocdList(*f)
		if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
			return nil, invalid("Tailscale süzgeci çok uzun")
		}
		*f = strings.Join(parts, ",")
	}
	if c.Tags != "" {
		parts := strings.Split(c.Tags, ",")
		for i, p := range parts {
			if !strings.HasPrefix(strings.ToLower(p), "tag:") {
				parts[i] = "tag:" + p
			}
		}
		c.Tags = strings.Join(parts, ",")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok çevrimdışı cihaz 0-100000 olmalı")
	}
	if c.MaxOfflineMin < 0 || c.MaxOfflineMin > 10080 {
		return nil, invalid("Çevrimdışı sayma süresi 0-10080 dakika olmalı")
	}
	if c.MinKeyDays < 0 || c.MinKeyDays > 365 {
		return nil, invalid("Anahtar süresi uyarısı 0-365 gün olmalı")
	}
	return encode(c), nil
}

func (tailscaleChecker) Target(raw json.RawMessage) string {
	var c TailscaleConfig
	json.Unmarshal(raw, &c)
	host := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		host = u.Host
	}
	if c.Tailnet != "" && c.Tailnet != "-" {
		return host + "/" + c.Tailnet
	}
	return host
}

type tailscaleDevice struct {
	Name              string   `json:"name"`
	Hostname          string   `json:"hostname"`
	Tags              []string `json:"tags"`
	Connected         *bool    `json:"connectedToControl"`
	LastSeen          string   `json:"lastSeen"`
	Expires           string   `json:"expires"`
	KeyExpiryDisabled bool     `json:"keyExpiryDisabled"`
	Authorized        *bool    `json:"authorized"`
	External          bool     `json:"isExternal"`
}

// label: MagicDNS adının ilk parçası, yoksa makine adı.
func (d tailscaleDevice) label() string {
	if n, _, _ := strings.Cut(d.Name, "."); n != "" {
		return n
	}
	return d.Hostname
}

func tailscaleTime(s string) (time.Time, bool) {
	if s == "" {
		return time.Time{}, false
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil || t.Year() <= 1 {
		return time.Time{}, false
	}
	return t, true
}

// tailscaleVerdict cihaz listesi yanıtını değerlendirir (saf).
func tailscaleVerdict(c TailscaleConfig, code int, ctype string, body []byte, now time.Time) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Tailscale API anahtarı reddedildi (HTTP %d): anahtarın süresini ve devices:core:read iznini denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Tailscale tailnet bulunamadı (HTTP 404): tailnet adını denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Tailscale yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Tailscale yanıtı HTTP %d", code)
	}
	var resp struct {
		Devices *[]tailscaleDevice `json:"devices"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Devices == nil {
		return false, "Tailscale yanıtı okunamadı: adres Tailscale API'si değil olabilir"
	}
	var names, tags []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	if c.Tags != "" {
		tags = strings.Split(c.Tags, ",")
	}
	grace := time.Duration(c.MaxOfflineMin) * time.Minute
	total := 0
	var bad, keys []string
	for _, d := range *resp.Devices {
		if d.External || (d.Authorized != nil && !*d.Authorized) {
			continue
		}
		if names != nil && !netbirdMatch(names, d.label()) && !netbirdMatch(names, d.Hostname) && !netbirdMatch(names, d.Name) {
			continue
		}
		if tags != nil {
			hit := false
			for _, t := range d.Tags {
				if netbirdMatch(tags, t) {
					hit = true
					break
				}
			}
			if !hit {
				continue
			}
		}
		total++
		name := truncate(d.label(), 60)
		if d.Connected == nil || !*d.Connected {
			seen, ok := tailscaleTime(d.LastSeen)
			if !ok || now.Sub(seen) > grace {
				bad = append(bad, name)
			}
		}
		if c.MinKeyDays > 0 && !d.KeyExpiryDisabled {
			if exp, ok := tailscaleTime(d.Expires); ok && exp.Sub(now) < time.Duration(c.MinKeyDays)*24*time.Hour {
				keys = append(keys, name)
			}
		}
	}
	if total == 0 && (names != nil || tags != nil) {
		return false, "Tailscale: süzgece uyan cihaz yok"
	}
	first := func(l []string) string {
		if len(l) > 5 {
			l = l[:5]
		}
		return strings.Join(l, ", ")
	}
	if len(bad) > c.MaxOffline {
		return false, fmt.Sprintf("Tailscale: %d/%d cihaz çevrimdışı: %s", len(bad), total, first(bad))
	}
	if c.KeyDown && len(keys) > 0 {
		return false, fmt.Sprintf("Tailscale: %d cihazın anahtar süresi doluyor: %s", len(keys), first(keys))
	}
	if len(keys) > 0 {
		return true, fmt.Sprintf("Tailscale çalışıyor: %d cihaz, %d çevrimdışı, %d anahtarın süresi doluyor: %s", total, len(bad), len(keys), first(keys))
	}
	if len(bad) > 0 {
		return true, fmt.Sprintf("Tailscale çalışıyor: %d cihaz, %d çevrimdışı", total, len(bad))
	}
	return true, fmt.Sprintf("Tailscale çalışıyor: %d cihaz", total)
}

func (tailscaleChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TailscaleConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v2/tailnet/"+url.PathEscape(c.Tailnet)+"/devices", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Bearer "+c.APIKey)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := tailscaleVerdict(c, resp.StatusCode, resp.Header.Get("Content-Type"), body, time.Now())
	return Result{Up: up, PingMs: ping, Message: msg}
}
