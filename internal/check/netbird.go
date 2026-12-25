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

// NetBird (WireGuard tabanlı ağ) izleyicisi. Yönetim API'sinde GET /api/peers
// "Authorization: Token <PAT>" ile okunur (bulut: https://api.netbird.io, kendi
// barındırılan: yönetim adresi). connected false eşlerin sayısı max_offline
// sınırını aşarsa down; ilk 5 çevrim dışı eşin adı iletide. peers süzgeci
// (virgülle, sonda * önek) ve group (grup adı) yalnız o eşleri sayar.
// Yönlendirme izlenmez. API, eş görme yetkisi olmayan kullanıcıya hata yerine boş
// liste döndürür (0.86.0 ile ölçüldü); bu yüzden hiç eş görünmemesi de down'dır.

// netbirdUISegs pano sayfalarının ilk yol bölümleri: kopyalanan adres köke iner.
var netbirdUISegs = []string{"api", "peers", "peer", "control-center", "setup-keys", "access-control", "posture-checks",
	"group", "groups", "network", "networks", "network-routes", "exit-nodes", "reverse-proxy", "agent-network", "dns", "team", "events",
	"activity", "settings", "integrations", "install", "setup"}

type NetbirdConfig struct {
	URL        string `json:"url"`             // ör. https://api.netbird.io
	Token      string `json:"token,omitempty"` // kişisel erişim belirteci (PAT)
	Peers      string `json:"peers,omitempty"` // virgülle eş adları, sonda * önek
	Group      string `json:"group,omitempty"`
	MaxOffline int    `json:"max_offline"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type netbirdChecker struct{}

func init() { Register("netbird", netbirdChecker{}) }

func (netbirdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NetbirdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, netbirdUISegs...)
	if strings.EqualFold(c.URL, "https://app.netbird.io") {
		c.URL = "https://api.netbird.io" // bulutta pano ile API ayrı adreste
	}
	if c.URL == "" {
		return nil, invalid("NetBird adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("NetBird adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("NetBird erişim belirteci gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("NetBird erişim belirteci geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.Peers, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("NetBird eş süzgeci çok uzun")
	}
	c.Peers = strings.Join(parts, ",")
	c.Group = strings.TrimSpace(c.Group)
	if len(c.Group) > 200 {
		return nil, invalid("NetBird grup adı çok uzun")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 100000 {
		return nil, invalid("En çok çevrim dışı eş 0-100000 olmalı")
	}
	return encode(c), nil
}

func (netbirdChecker) Target(raw json.RawMessage) string {
	var c NetbirdConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type netbirdPeer struct {
	Name      string `json:"name"`
	Hostname  string `json:"hostname"`
	IP        string `json:"ip"`
	Connected *bool  `json:"connected"`
	Groups    []struct {
		Name string `json:"name"`
	} `json:"groups"`
}

// netbirdMatch eş adını süzgeçle karşılaştırır (büyük/küçük harf duyarsız; sonda * önek).
func netbirdMatch(filter []string, name string) bool {
	if len(filter) == 0 {
		return true
	}
	n := strings.ToLower(name)
	for _, f := range filter {
		f = strings.ToLower(f)
		if strings.HasSuffix(f, "*") {
			if strings.HasPrefix(n, strings.TrimSuffix(f, "*")) {
				return true
			}
		} else if n == f {
			return true
		}
	}
	return false
}

// netbirdVerdict yanıtı değerlendirir (saf).
func netbirdVerdict(c NetbirdConfig, code int, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return false, fmt.Sprintf("NetBird erişim belirteci reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return false, "NetBird API ucu bulunamadı (HTTP 404): yönetim adresini denetleyin"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("NetBird yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusBadRequest && strings.Contains(string(body), "HTTP request to an HTTPS server"):
		return false, "NetBird TLS bekliyor: adresi https:// ile yazın"
	case code != http.StatusOK:
		return false, fmt.Sprintf("NetBird yanıtı HTTP %d", code)
	case strings.HasPrefix(strings.TrimSpace(string(body)), "<"):
		return false, "NetBird API'si yerine web sayfası döndü: yönetim adresini denetleyin"
	}
	var peers []netbirdPeer
	if err := json.Unmarshal(body, &peers); err != nil || peers == nil {
		return false, "NetBird yanıtı okunamadı: adres NetBird yönetim API'si değil olabilir"
	}
	var filter []string
	if c.Peers != "" {
		filter = strings.Split(c.Peers, ",")
	}
	total := 0
	var off []string
	for _, p := range peers {
		if p.Connected == nil {
			return false, "NetBird yanıtı okunamadı: adres NetBird yönetim API'si değil olabilir"
		}
		name := p.Name
		if name == "" {
			name = p.Hostname
		}
		if name == "" {
			name = p.IP
		}
		if !netbirdMatch(filter, name) && (p.Hostname == "" || !netbirdMatch(filter, p.Hostname)) {
			continue
		}
		if c.Group != "" {
			in := false
			for _, g := range p.Groups {
				if strings.EqualFold(g.Name, c.Group) {
					in = true
					break
				}
			}
			if !in {
				continue
			}
		}
		total++
		if !*p.Connected {
			off = append(off, truncate(name, 60))
		}
	}
	if len(peers) == 0 {
		return false, "NetBird hiç eş döndürmedi: ağda eş yok ya da belirtecin kullanıcısı eşleri göremiyor"
	}
	if total == 0 && (len(filter) > 0 || c.Group != "") {
		return false, "NetBird: süzgece uyan eş yok"
	}
	if len(off) > c.MaxOffline {
		list := off
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("NetBird: %d/%d eş çevrim dışı: %s", len(off), total, strings.Join(list, ", "))
	}
	if len(off) > 0 {
		return true, fmt.Sprintf("NetBird çalışıyor: %d eş, %d çevrim dışı", total, len(off))
	}
	return true, fmt.Sprintf("NetBird çalışıyor: %d eş bağlı", total)
}

func (netbirdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NetbirdConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/peers", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("Authorization", "Token "+c.Token)
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
	ping := time.Since(start).Milliseconds()
	up, msg := netbirdVerdict(c, resp.StatusCode, body)
	return Result{Up: up, PingMs: ping, Message: msg}
}
