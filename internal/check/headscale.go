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

// Headscale izleyicisi. GET /api/v1/node "Authorization: Bearer <API anahtarı>"
// ile okunur (anahtar: headscale apikeys create). online false olan düğüm
// sayısı max_offline sınırını aşarsa down; ilk 5 ad iletide. Süresi dolmuş
// (expiry geçmiş) düğümler çevrimdışı sayılmaz, iletiye yazılır; expired_down
// açıksa onlar da kesinti sayılır. names (virgülle, sonda * önek) düğüm adına
// (givenName ya da name), users kullanıcı adına uyar; uyan düğüm yoksa down.
// Yalnız okuma; yönlendirme izlenmez, anahtar iletiye girmez.

type HeadscaleConfig struct {
	URL         string `json:"url"`
	APIKey      string `json:"api_key,omitempty"`
	Names       string `json:"names,omitempty"`
	Users       string `json:"users,omitempty"`
	MaxOffline  int    `json:"max_offline"`
	ExpiredDown bool   `json:"expired_down,omitempty"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type headscaleChecker struct{}

func init() { Register("headscale", headscaleChecker{}) }

func (headscaleChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HeadscaleConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Pano ayrı kurulur, aynı alan adında durur: headscale-ui /web, Headplane /admin.
	c.URL = panoKoku(c.URL, "web", "admin", "swagger", "apple", "windows")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1/node")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Headscale adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Headscale adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.APIKey), "Bearer "))
	if c.APIKey == "" {
		return nil, invalid("Headscale API anahtarı gerekli")
	}
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t") {
		return nil, invalid("Headscale API anahtarı geçersiz")
	}
	for _, f := range []*string{&c.Names, &c.Users} {
		parts := argocdList(*f)
		if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
			return nil, invalid("Headscale süzgeci çok uzun")
		}
		*f = strings.Join(parts, ",")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok çevrimdışı düğüm 0-100000 olmalı")
	}
	return encode(c), nil
}

func (headscaleChecker) Target(raw json.RawMessage) string {
	var c HeadscaleConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type headscaleNode struct {
	Name       string  `json:"name"`
	GivenName  string  `json:"givenName"`
	GivenName2 string  `json:"given_name"`
	Online     bool    `json:"online"`
	Expiry     *string `json:"expiry"`
	User       *struct {
		Name string `json:"name"`
	} `json:"user"`
}

func (n headscaleNode) label() string {
	switch {
	case n.GivenName != "":
		return n.GivenName
	case n.GivenName2 != "":
		return n.GivenName2
	}
	return n.Name
}

// headscaleExpired: expiry boş ya da sıfır zaman ise süre yoktur.
func headscaleExpired(exp *string, now time.Time) bool {
	if exp == nil || *exp == "" {
		return false
	}
	t, err := time.Parse(time.RFC3339Nano, *exp)
	if err != nil || t.Year() <= 1 {
		return false
	}
	return t.Before(now)
}

// headscaleVerdict düğüm listesi yanıtını değerlendirir (saf).
func headscaleVerdict(c HeadscaleConfig, code int, ctype string, body []byte, now time.Time) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("Headscale API anahtarı reddedildi (HTTP %d): anahtarın süresini denetleyin", code)
	case code == http.StatusNotFound:
		return false, "Headscale API ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("Headscale yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("Headscale yanıtı HTTP %d", code)
	}
	var resp struct {
		Nodes *[]headscaleNode `json:"nodes"`
	}
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &resp) != nil || resp.Nodes == nil {
		return false, "Headscale yanıtı okunamadı: adres Headscale API'si değil olabilir"
	}
	nodes := *resp.Nodes
	var names, users []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	if c.Users != "" {
		users = strings.Split(c.Users, ",")
	}
	total, expired := 0, 0
	var bad []string
	for _, n := range nodes {
		if names != nil && !netbirdMatch(names, n.label()) && !netbirdMatch(names, n.Name) {
			continue
		}
		user := ""
		if n.User != nil {
			user = n.User.Name
		}
		if users != nil && !netbirdMatch(users, user) {
			continue
		}
		total++
		name := truncate(n.label(), 60)
		if headscaleExpired(n.Expiry, now) {
			expired++
			if c.ExpiredDown {
				bad = append(bad, name+" (expired)")
			}
			continue
		}
		if !n.Online {
			bad = append(bad, name)
		}
	}
	if total == 0 && (names != nil || users != nil) {
		return false, "Headscale: süzgece uyan düğüm yok"
	}
	if len(bad) > c.MaxOffline {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Headscale: %d/%d düğüm çevrimdışı: %s", len(bad), total, strings.Join(list, ", "))
	}
	if len(bad) > 0 || expired > 0 {
		return true, fmt.Sprintf("Headscale çalışıyor: %d düğüm, %d çevrimdışı, %d süresi dolmuş", total, len(bad), expired)
	}
	return true, fmt.Sprintf("Headscale çalışıyor: %d düğüm", total)
}

func (headscaleChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HeadscaleConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/node", nil)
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
	up, msg := headscaleVerdict(c, resp.StatusCode, resp.Header.Get("Content-Type"), body, time.Now())
	return Result{Up: up, PingMs: ping, Message: msg}
}
