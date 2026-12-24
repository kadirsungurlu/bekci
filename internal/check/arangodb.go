package check

import (
	"context"
	"crypto/tls"
	"encoding/base64"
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

// ArangoDB izleyicisi. GET /_admin/server/availability (varsayılan 8529):
// 200 dışı (503: başlıyor, kapanıyor, etkin yedekte izleyen) down; mode
// "readonly" ise down (readonly_ok ile kapatılır). cluster açıkken
// koordinatörden GET /_admin/cluster/health okunur: Status GOOD olmayan
// düğüm sayısı max_bad sınırını aşarsa down.
// Kimlik: isteğe bağlı Basic ya da JWT (Bearer), birlikte değil. availability
// kimliği denetlemez; kimlik verilmişse ayrıca kullanıcının kendi kaydı
// (GET /_api/user/<ad>, _system erişimi istemez) okunur, 401 ise down.

type ArangoConfig struct {
	URL        string `json:"url"` // ör. http://arangodb:8529
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Token      string `json:"token,omitempty"`
	Cluster    bool   `json:"cluster,omitempty"`
	MaxBad     int    `json:"max_bad,omitempty"`
	ReadonlyOK bool   `json:"readonly_ok,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type arangoChecker struct{}

func init() { Register("arangodb", arangoChecker{}) }

func (arangoChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ArangoConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "_db", "_admin", "_api", "_open")
	c.Username = strings.TrimSpace(c.Username)
	c.Token = strings.TrimSpace(c.Token)
	if c.URL == "" {
		return nil, invalid("ArangoDB adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("ArangoDB adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("ArangoDB adresinde sorgu ya da kimlik olmamalı")
	}
	if c.Token != "" && c.Username != "" {
		return nil, invalid("Belirteç ve kullanıcı adı birlikte verilemez")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MaxBad < 0 || c.MaxBad > 1000 {
		return nil, invalid("Sağlıksız düğüm sınırı 0-1000 arasında olmalı")
	}
	if !c.Cluster {
		c.MaxBad = 0
	}
	return encode(c), nil
}

func (arangoChecker) Target(raw json.RawMessage) string {
	var c ArangoConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type arangoHealth struct {
	Health map[string]struct {
		Role      string `json:"Role"`
		ShortName string `json:"ShortName"`
		Status    string `json:"Status"`
	} `json:"Health"`
}

// arangoClusterVerdict küme sağlığından sonucu üretir (saf).
func arangoClusterVerdict(c ArangoConfig, h arangoHealth, ping int64) Result {
	if len(h.Health) == 0 {
		return Result{Up: false, PingMs: ping, Message: "ArangoDB: küme sağlığında düğüm yok"}
	}
	ids := make([]string, 0, len(h.Health))
	for id := range h.Health {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	roles := map[string]int{}
	var bads []string
	badN := 0
	for _, id := range ids {
		n := h.Health[id]
		roles[n.Role]++
		if strings.EqualFold(n.Status, "GOOD") {
			continue
		}
		badN++
		if len(bads) < 5 {
			name := n.ShortName
			if name == "" {
				name = id
			}
			bads = append(bads, fmt.Sprintf("%s (%s)", name, n.Status))
		}
	}
	if badN > c.MaxBad {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ArangoDB: sağlıksız düğüm %d (en çok %d): %s", badN, c.MaxBad, strings.Join(bads, ", "))}
	}
	msg := fmt.Sprintf("ArangoDB kümesi sağlıklı: %d düğüm (%d DBServer, %d koordinatör, %d agent)",
		len(ids), roles["DBServer"], roles["Coordinator"], roles["Agent"])
	if badN > 0 {
		msg += fmt.Sprintf(", %d sağlıksız", badN)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

// arangoAuthPath kimliği doğrulayan ucu verir: kullanıcı adı bilinirse kendi
// kaydı, adsız (sunucu) JWT'de sürüm ucu. Kimlik yoksa boş.
func arangoAuthPath(c ArangoConfig) string {
	name := c.Username
	if c.Token != "" {
		if p := strings.Split(c.Token, "."); len(p) == 3 {
			var claims struct {
				User string `json:"preferred_username"`
			}
			if b, err := base64.RawURLEncoding.DecodeString(strings.TrimRight(p[1], "=")); err == nil {
				_ = json.Unmarshal(b, &claims)
			}
			name = claims.User
		}
	}
	switch {
	case name != "":
		return "/_api/user/" + url.PathEscape(name)
	case c.Token != "":
		return "/_api/version"
	}
	return ""
}

func (arangoChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ArangoConfig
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
	// auth: yalnız kimlik sınanır; 401 ve 5xx dışındaki yanıtlar geçer (kimlik
	// doğrulaması kapalı sunucuda kullanıcı bulunmaz, 404).
	get := func(path string, cluster, auth bool, v any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "bearer "+c.Token)
		} else if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
		}
		switch code := resp.StatusCode; {
		case auth && code != http.StatusUnauthorized && code < 500:
			return nil
		case code == http.StatusServiceUnavailable && !cluster:
			return &Result{Up: false, PingMs: ping, Message: "ArangoDB hizmet vermiyor (HTTP 503): başlıyor, kapanıyor ya da etkin yedekte izleyen sunucu"}
		case code == http.StatusNotFound:
			return &Result{Up: false, PingMs: ping, Message: "Yanıt ArangoDB gibi görünmüyor (HTTP 404): adres ArangoDB kök adresi olmalı (varsayılan 8529)"}
		case code == http.StatusUnauthorized:
			return &Result{Up: false, PingMs: ping, Message: "ArangoDB kimlik bilgisi reddedildi (HTTP 401)"}
		case cluster && (code == http.StatusForbidden || code == http.StatusNotImplemented):
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme sağlığı okunamadı (HTTP %d): adres bir koordinatör olmalı", code)}
		case code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: "ArangoDB erişimi reddetti (HTTP 403)"}
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ArangoDB yönlendirdi (HTTP %d): adres yanlış olabilir", code)}
		case code != http.StatusOK:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ArangoDB yanıtı HTTP %d", code)}
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "ArangoDB yanıtı okunamadı"}
		}
		return nil
	}
	var avail struct {
		Mode *string `json:"mode"`
	}
	if r := get("/_admin/server/availability", false, false, &avail); r != nil {
		return *r
	}
	if avail.Mode == nil {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "ArangoDB yanıtı okunamadı"}
	}
	mode := strings.ToLower(*avail.Mode)
	if mode == "readonly" && !c.ReadonlyOK {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "ArangoDB salt okunur kipte"}
	}
	if p := arangoAuthPath(c); p != "" {
		if r := get(p, false, true, nil); r != nil {
			return *r
		}
	}
	if !c.Cluster {
		msg := "ArangoDB hizmet veriyor"
		if mode == "readonly" {
			msg += " (salt okunur)"
		}
		return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	var h arangoHealth
	if r := get("/_admin/cluster/health", true, false, &h); r != nil {
		return *r
	}
	return arangoClusterVerdict(c, h, time.Since(start).Milliseconds())
}
