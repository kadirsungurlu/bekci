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

// Kong Gateway izleyicisi: yönetim API'sinden (admin, genelde :8001) ya da
// durum API'sinden (status_listen, genelde :8100) GET /status okunur;
// database.reachable false ise çalışmıyor. GET /status/ready (Kong 3.3+)
// 503 dönerse çalışmıyor (404 eski sürüm, atlanır). max_connections > 0
// ise etkin bağlantı sayısı bu sınırı aşınca çalışmıyor. Upstream süzgeci
// verilirse her biri için GET /upstreams/<ad>/health okunur: UNHEALTHY ya
// da DNS_ERROR hedef sayısı max_unhealthy sınırını aşarsa, upstream
// bulunamazsa ya da hiç hedefi yoksa çalışmıyor. RBAC açıksa
// Kong-Admin-Token başlığı gönderilir (sır).

type KongConfig struct {
	URL            string `json:"url"`                 // ör. http://kong.example.com:8001
	Token          string `json:"token,omitempty"`     // Kong-Admin-Token
	Upstreams      string `json:"upstreams,omitempty"` // virgülle ayrılmış upstream adları
	MaxUnhealthy   int    `json:"max_unhealthy"`
	MaxConnections int    `json:"max_connections"` // 0 kapalı
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type kongChecker struct{}

func init() { Register("kong", kongChecker{}) }

func (kongChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KongConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Kong yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Kong yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Kong yönetim adresinde sorgu ya da kimlik olmamalı")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Kong belirteci geçersiz")
	}
	list := caddyList(c.Upstreams)
	if len(list) > 50 {
		return nil, invalid("En çok 50 upstream adı girilebilir")
	}
	for _, n := range list {
		if len(n) > 255 || strings.ContainsAny(n, " \t\r\n\"/?#") {
			return nil, invalid("Upstream adı geçersiz")
		}
	}
	c.Upstreams = strings.Join(list, ",")
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 10000 {
		return nil, invalid("Sağlıksız hedef sınırı 0-10000 arasında olmalı")
	}
	if c.MaxConnections < 0 || c.MaxConnections > 10000000 {
		return nil, invalid("Bağlantı sınırı 0-10000000 arasında olmalı")
	}
	return encode(c), nil
}

func (kongChecker) Target(raw json.RawMessage) string {
	var c KongConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type kongStatus struct {
	Database *struct {
		Reachable *bool `json:"reachable"`
	} `json:"database"`
	Server *struct {
		Active   int64 `json:"connections_active"`
		Requests int64 `json:"total_requests"`
	} `json:"server"`
}

type kongHealth struct {
	Offset json.RawMessage `json:"offset"`
	Data   []struct {
		Target string `json:"target"`
		Health string `json:"health"`
	} `json:"data"`
}

func (kongChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KongConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Kong-Admin-Token", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/status", 64<<10)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kong yetki reddi (HTTP %d): belirteci denetleyin", code)}
	}
	var st kongStatus
	if code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.Server == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Kong /status ucu gibi görünmüyor (HTTP %d)", code)}
	}
	if st.Database != nil && st.Database.Reachable != nil && !*st.Database.Reachable {
		return Result{Up: false, PingMs: ping, Message: "Kong veritabanına erişemiyor (database.reachable false)"}
	}
	code, body, err = get("/status/ready", 4<<10)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusServiceUnavailable {
		var m struct {
			Message string `json:"message"`
		}
		json.Unmarshal(body, &m)
		msg := strings.TrimSpace(m.Message)
		if msg == "" || len(msg) > 120 {
			msg = "?"
		}
		return Result{Up: false, PingMs: ping, Message: "Kong hazır değil (/status/ready): " + msg}
	}
	head := fmt.Sprintf("Kong: %d etkin bağlantı, %d istek", st.Server.Active, st.Server.Requests)
	if c.MaxConnections > 0 && st.Server.Active > int64(c.MaxConnections) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kong: %d etkin bağlantı (sınır %d)", st.Server.Active, c.MaxConnections)}
	}
	ups := caddyList(c.Upstreams)
	if len(ups) == 0 {
		return Result{Up: true, PingMs: ping, Message: head}
	}
	health := map[string]*kongHealth{}
	for _, n := range ups {
		// Kong varsayılan olarak 100 hedef döner; kalanı offset ile okunur.
		var all *kongHealth
		offset := ""
		for page := 0; page < kongMaxPages; page++ {
			path := "/upstreams/" + url.PathEscape(n) + "/health?size=1000"
			if offset != "" {
				path += "&offset=" + url.QueryEscape(offset)
			}
			code, body, err := get(path, 4<<20)
			if err != nil {
				return down(describeErr(ctx, err))
			}
			if code == http.StatusNotFound && all == nil {
				break
			}
			var h kongHealth
			if code != http.StatusOK || json.Unmarshal(body, &h) != nil || h.Data == nil {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Kong upstream sağlık ucu gibi görünmüyor (%s, HTTP %d)", n, code)}
			}
			if all == nil {
				all = &h
			} else {
				all.Data = append(all.Data, h.Data...)
			}
			next := kongOffset(h.Offset)
			if next == "" || next == offset {
				break
			}
			if page == kongMaxPages-1 {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kong upstream hedef listesi sonuna kadar okunamadı (%s)", n)}
			}
			offset = next
		}
		health[n] = all
		if all == nil {
			// Durum API'sinde (status_listen) upstream uçları hiç yoktur.
			if code, _, err := get("/upstreams?size=1", 4<<20); err == nil && code == http.StatusNotFound {
				return Result{Up: false, PingMs: ping, Message: "Kong durum API'si (status_listen) upstream sağlığını vermez: yönetim API'si (admin_listen) adresini girin"}
			}
		}
	}
	return kongVerdict(c, ups, health, head, ping)
}

// kongMaxPages tek upstream için okunan en çok sayfa (sayfa 1000 hedef).
const kongMaxPages = 20

// kongOffset sonraki sayfanın imini okur; Kong bunu sayı ya da metin verir.
func kongOffset(raw json.RawMessage) string {
	s := strings.TrimSpace(string(raw))
	if s == "" || s == "null" {
		return ""
	}
	var q string
	if json.Unmarshal(raw, &q) == nil {
		return q
	}
	return s
}

// kongVerdict upstream hedef durumlarını sınırla karşılaştırır (saf).
// health[ad] nil ise upstream bulunamadı.
func kongVerdict(c KongConfig, ups []string, health map[string]*kongHealth, head string, ping int64) Result {
	var missing, empty, bad []string
	total := 0
	for _, n := range ups {
		h := health[n]
		if h == nil {
			missing = append(missing, n)
			continue
		}
		if len(h.Data) == 0 {
			empty = append(empty, n)
			continue
		}
		for _, t := range h.Data {
			total++
			switch strings.ToUpper(t.Health) {
			case "UNHEALTHY", "DNS_ERROR":
				bad = append(bad, fmt.Sprintf("%s/%s (%s)", n, t.Target, strings.ToLower(t.Health)))
			}
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Kong upstream bulunamadı: " + caddyNames(missing)}
	}
	if len(empty) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Kong upstream hedefi yok: " + caddyNames(empty)}
	}
	n := len(bad)
	if n == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s; %d upstream, %d hedef sağlıklı", head, len(ups), total)}
	}
	if n > c.MaxUnhealthy {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Kong: %d/%d hedef sağlıksız (sınır %d): %s", n, total, c.MaxUnhealthy, caddyNames(bad))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kong: %d/%d hedef sağlıksız, sınır içinde: %s", n, total, caddyNames(bad))}
}
