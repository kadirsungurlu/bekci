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

// Caddy izleyicisi: yönetim API'sinden (varsayılan :2019) GET
// /reverse_proxy/upstreams okunur. Her upstream için fails (pasif sağlık
// denetiminin fail_duration penceresindeki hata sayısı) > 0 ise upstream
// hatalı sayılır; hatalı upstream sayısı max_failing sınırını aşarsa
// çalışmıyor sayılır. Adres süzgeci verilirse yalnız o upstream'ler sayılır
// ve listede olmayan süzgeç adresi de çalışmıyor sayılır. fails yalnız pasif
// denetimle dolar: etkin sağlık denetiminde (health_uri) düşen upstream orada
// fails 0 görünür, bu yüzden aynı API'nin /metrics ucundaki
// caddy_reverse_proxy_upstreams_healthy ölçüsü de okunur (Caddy 10 sn'de bir
// günceller; uç yoksa atlanır). Yönetim API'si
// kimlik istemez; joker olmayan adreste dinliyorsa Host başlığını denetler.

type CaddyConfig struct {
	URL        string `json:"url"`                 // ör. http://caddy.example.com:2019
	Upstreams  string `json:"upstreams,omitempty"` // virgülle ayrılmış adresler (ör. app1:8080)
	MaxFailing int    `json:"max_failing"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type caddyChecker struct{}

func init() { Register("caddy", caddyChecker{}) }

func caddyList(s string) []string {
	var out []string
	seen := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		p = strings.TrimSpace(p)
		if p != "" && !seen[p] {
			seen[p] = true
			out = append(out, p)
		}
	}
	return out
}

func (caddyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CaddyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Caddy yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Caddy yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Caddy yönetim adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	ups := caddyList(c.Upstreams)
	if len(ups) > 50 {
		return nil, invalid("En çok 50 upstream adresi girilebilir")
	}
	for _, a := range ups {
		if strings.ContainsAny(a, " \t\r\n\"") || len(a) > 255 {
			return nil, invalid("Upstream adresi geçersiz")
		}
	}
	c.Upstreams = strings.Join(ups, ",")
	if c.MaxFailing < 0 || c.MaxFailing > 1000 {
		return nil, invalid("Hatalı upstream sınırı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (caddyChecker) Target(raw json.RawMessage) string {
	var c CaddyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type caddyUpstream struct {
	Address     string `json:"address"`
	NumRequests int    `json:"num_requests"`
	Fails       int    `json:"fails"`
	unhealthy   bool   // /metrics: caddy_reverse_proxy_upstreams_healthy 0
}

// caddyUnhealthy metrik metninden sağlıksız (0) upstream adreslerini çıkarır (saf).
func caddyUnhealthy(text string) map[string]bool {
	out := map[string]bool{}
	for _, line := range strings.Split(text, "\n") {
		if !strings.HasPrefix(line, "caddy_reverse_proxy_upstreams_healthy{") {
			continue
		}
		_, labels, v, ok := promSample(strings.TrimSpace(line))
		if !ok || v != 0 {
			continue
		}
		for _, l := range labels {
			if l.name == "upstream" {
				out[l.value] = true
			}
		}
	}
	return out
}

func (caddyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CaddyConfig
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
	get := func(path, accept string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", accept)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/reverse_proxy/upstreams", "application/json")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: "Caddy yönetim API'si isteği reddetti (HTTP 403): admin listen joker adreste değilse origins ayarına bu adresi ekleyin"}
	}
	var ups []caddyUpstream
	if code != http.StatusOK || json.Unmarshal(body, &ups) != nil || ups == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Caddy /reverse_proxy/upstreams ucu gibi görünmüyor (HTTP %d)", code)}
	}
	if code, body, err := get("/metrics", "text/plain"); err == nil && code == http.StatusOK {
		bad := caddyUnhealthy(string(body))
		for i := range ups {
			ups[i].unhealthy = bad[ups[i].Address]
		}
	}
	return caddyVerdict(c, ups, ping)
}

// caddyVerdict upstream listesini sınır ve süzgeçle karşılaştırır (saf).
func caddyVerdict(c CaddyConfig, ups []caddyUpstream, ping int64) Result {
	filter := caddyList(c.Upstreams)
	want := map[string]bool{}
	for _, a := range filter {
		want[a] = true
	}
	seen := map[string]bool{}
	var failing []string
	total := 0
	for _, u := range ups {
		if len(want) > 0 && !want[u.Address] {
			continue
		}
		if seen[u.Address] {
			continue
		}
		seen[u.Address] = true
		total++
		if u.Fails > 0 {
			failing = append(failing, fmt.Sprintf("%s (%d)", u.Address, u.Fails))
		} else if u.unhealthy {
			failing = append(failing, u.Address)
		}
	}
	var missing []string
	for _, a := range filter {
		if !seen[a] {
			missing = append(missing, a)
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Caddy upstream bulunamadı: " + caddyNames(missing)}
	}
	if total == 0 {
		return Result{Up: false, PingMs: ping, Message: "Caddy'de reverse_proxy upstream'i yok"}
	}
	if len(failing) == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Caddy: %d upstream, hatalı yok", total)}
	}
	n := len(failing)
	if n > c.MaxFailing {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Caddy: %d/%d upstream hatalı (sınır %d): %s", n, total, c.MaxFailing, caddyNames(failing))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Caddy: %d/%d upstream hatalı, sınır içinde: %s", n, total, caddyNames(failing))}
}

func caddyNames(list []string) string {
	sort.Strings(list)
	more := ""
	if len(list) > 5 {
		more = fmt.Sprintf(" (+%d)", len(list)-5)
		list = list[:5]
	}
	return strings.Join(list, ", ") + more
}
