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
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// NATS izleyicisi: sunucunun izleme portuna (http_port, genelde 8222) bakar.
// GET /healthz "ok" değilse (JetStream hazır değil, sunucu kapanıyor) down;
// 2.7 öncesi sunucularda /healthz yoksa (404) yalnız /varz okunur. /varz'dan
// bağlantı doluluğu (connections / max_connections) ve slow_consumers sayacı
// değerlendirilir; sayaç iki denetim arasında artarsa down (isteğe bağlı).

type NATSConfig struct {
	URL        string `json:"url"`                      // ör. http://nats.example.com:8222
	MaxConnPct int    `json:"max_conn_pct,omitempty"`   // 0 = denetlenmez
	SlowCheck  bool   `json:"slow_consumers,omitempty"` // yeni yavaş tüketici = down
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type natsChecker struct{}

func init() { Register("nats", natsChecker{}) }

func (natsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NATSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("NATS izleme adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("NATS izleme adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("NATS izleme adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	if c.MaxConnPct < 0 || c.MaxConnPct > 100 {
		return nil, invalid("Bağlantı doluluğu sınırı 0-100 arasında olmalı")
	}
	return encode(c), nil
}

func (natsChecker) Target(raw json.RawMessage) string {
	var c NATSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type natsVarz struct {
	ServerName     string `json:"server_name"`
	Version        string `json:"version"`
	Connections    int    `json:"connections"`
	MaxConnections int    `json:"max_connections"`
	SlowConsumers  int64  `json:"slow_consumers"`
}

// natsSlowSeen son görülen slow_consumers sayacı (adres başına, bellekte).
var natsSlowSeen sync.Map

func (natsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NATSConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/healthz")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code != http.StatusNotFound {
		var h struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		}
		if json.Unmarshal(body, &h) != nil || h.Status == "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt NATS izleme ucu gibi görünmüyor (HTTP %d)", code)}
		}
		if code != http.StatusOK || h.Status != "ok" {
			msg := h.Error
			if msg == "" {
				msg = h.Status
			}
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("NATS sağlıklı değil (HTTP %d): %s", code, truncate(msg, 200))}
		}
	}
	code, body, err = get("/varz")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var v natsVarz
	if code != http.StatusOK || json.Unmarshal(body, &v) != nil || v.Version == "" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("NATS /varz yanıtı okunamadı (HTTP %d)", code)}
	}
	var prev int64
	p, hasPrev := natsSlowSeen.Swap(c.URL, v.SlowConsumers)
	if hasPrev {
		prev = p.(int64)
	}
	return natsVerdict(c, v, prev, hasPrev, ping)
}

// natsVerdict /varz değerlerini yapılandırmaya göre değerlendirir (saf).
func natsVerdict(c NATSConfig, v natsVarz, prev int64, hasPrev bool, ping int64) Result {
	name := "" // " <server_name>"; ad verilmemiş sunucuda kimlik yazılmaz
	if v.ServerName != "" && !natsServerID(v.ServerName) {
		name = " " + v.ServerName
	}
	if c.SlowCheck && hasPrev && v.SlowConsumers > prev {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("NATS%s: son denetimden beri %d yavaş tüketici (toplam %d)", name, v.SlowConsumers-prev, v.SlowConsumers)}
	}
	if c.MaxConnPct > 0 && v.MaxConnections > 0 {
		pct := v.Connections * 100 / v.MaxConnections
		if pct >= c.MaxConnPct {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("NATS%s: bağlantı doluluğu %%%d (%d/%d, sınır %%%d)", name, pct, v.Connections, v.MaxConnections, c.MaxConnPct)}
		}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("NATS%s %s sağlıklı; %d bağlantı", name, v.Version, v.Connections)}
}

// natsServerID server_name verilmemiş sunucuda ad yerine gelen 56 karakterlik
// kimliği tanır (NATS 2.15.4: "NBIGV...R4"); iletiye okunur ad yazılır.
func natsServerID(s string) bool {
	if len(s) != 56 || s[0] != 'N' {
		return false
	}
	for _, r := range s {
		if !(r >= 'A' && r <= 'Z' || r >= '2' && r <= '7') {
			return false
		}
	}
	return true
}
