package check

import (
	"context"
	"crypto/tls"
	"crypto/x509"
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

// etcd izleyicisi (ÜRÜN-173): GET /health ({"health":"true"}; lider yoksa ya
// da alarm varsa false). İsteğe bağlı GET /metrics: etcd_server_has_leader 0
// ise down, etcd_server_leader_changes_seen_total iki denetim arasında
// sınırdan çok arttıysa down, etcd_mvcc_db_total_size_in_bytes /
// etcd_server_quota_backend_bytes yüzdesi sınırı aşarsa down. İstemci
// sertifikası (mTLS) http türüyle aynı alanlarla verilir.

type EtcdConfig struct {
	URL              string `json:"url"` // ör. https://etcd1.example.com:2379
	Metrics          bool   `json:"metrics"`
	MaxLeaderChanges int    `json:"max_leader_changes"` // 0 = denetlenmez
	MaxDBPct         int    `json:"max_db_pct"`         // 0 = denetlenmez
	TLSCert          string `json:"tls_cert,omitempty"`
	TLSKey           string `json:"tls_key,omitempty"`
	TLSCA            string `json:"tls_ca,omitempty"`
	IgnoreTLS        bool   `json:"ignore_tls"`
}

type etcdChecker struct{}

func init() { Register("etcd", etcdChecker{}) }

func (etcdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EtcdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("etcd adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("etcd adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("etcd adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	if c.MaxLeaderChanges < 0 || c.MaxLeaderChanges > 10000 {
		return nil, invalid("Lider değişimi sınırı 0-10000 arasında olmalı")
	}
	if c.MaxDBPct < 0 || c.MaxDBPct > 100 {
		return nil, invalid("Veritabanı doluluk sınırı 0-100 arasında olmalı")
	}
	if !c.Metrics {
		c.MaxLeaderChanges, c.MaxDBPct = 0, 0
	}
	c.TLSCert, c.TLSKey, c.TLSCA = cleanPEM(c.TLSCert), cleanPEM(c.TLSKey), cleanPEM(c.TLSCA)
	if len(c.TLSCert) > maxPEM || len(c.TLSKey) > maxPEM || len(c.TLSCA) > maxPEM {
		return nil, invalid("Sertifika ve anahtar alanları en fazla 64 KB olabilir")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return nil, invalid("İstemci sertifikası ve özel anahtarı birlikte girilmeli")
	}
	if c.TLSCert != "" {
		if _, err := tls.X509KeyPair([]byte(c.TLSCert), []byte(c.TLSKey)); err != nil {
			return nil, invalid("İstemci sertifikası veya özel anahtar geçersiz (PEM biçiminde olmalı ve birbirine uymalı)")
		}
	}
	if c.TLSCA != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(c.TLSCA)) {
		return nil, invalid("Kök sertifika (CA) PEM biçiminde geçerli bir sertifika içermeli")
	}
	return encode(c), nil
}

func (etcdChecker) Target(raw json.RawMessage) string {
	var c EtcdConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// etcdLeaderSeen son görülen lider değişimi sayacı (adres başına, bellekte).
var etcdLeaderSeen sync.Map

type etcdMetrics struct {
	hasLeader, leaderChanges, dbSize, quota float64
	seen                                    map[string]bool
}

func parseEtcdMetrics(body []byte) etcdMetrics {
	m := etcdMetrics{seen: map[string]bool{}}
	for _, line := range strings.Split(string(body), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || line[0] == '#' {
			continue
		}
		name, _, v, ok := promSample(line)
		if !ok {
			continue
		}
		switch name {
		case "etcd_server_has_leader":
			m.hasLeader = v
		case "etcd_server_leader_changes_seen_total":
			m.leaderChanges = v
		case "etcd_mvcc_db_total_size_in_bytes":
			m.dbSize = v
		case "etcd_server_quota_backend_bytes":
			m.quota = v
		default:
			continue
		}
		m.seen[name] = true
	}
	return m
}

func (etcdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EtcdConfig
	json.Unmarshal(raw, &c)
	tc, err := clientTLSConfig(HTTPConfig{IgnoreTLS: c.IgnoreTLS, TLSCA: c.TLSCA, TLSCert: c.TLSCert, TLSKey: c.TLSKey})
	if err != nil {
		return down(err.Error())
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   tc,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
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
	code, body, err := get("/health", 64<<10)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var h struct {
		Health string `json:"health"`
		Reason string `json:"reason"`
	}
	if json.Unmarshal(body, &h) != nil || h.Health == "" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt etcd /health gibi görünmüyor (HTTP %d)", code)}
	}
	if h.Health != "true" {
		if h.Reason == "" {
			return Result{Up: false, PingMs: ping, Message: "etcd sağlıksız (sebep bildirilmedi)"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("etcd sağlıksız: %s", h.Reason)}
	}
	if !c.Metrics {
		return Result{Up: true, PingMs: ping, Message: "etcd sağlıklı"}
	}
	code, body, err = get("/metrics", 8<<20)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("etcd metrikleri okunamadı (HTTP %d)", code)}
	}
	m := parseEtcdMetrics(body)
	var prev float64
	var hasPrev bool
	if m.seen["etcd_server_leader_changes_seen_total"] {
		if p, ok := etcdLeaderSeen.Swap(c.URL, m.leaderChanges); ok {
			prev, hasPrev = p.(float64), true
		}
	}
	return etcdVerdict(c, m, prev, hasPrev, ping)
}

// etcdVerdict metrikleri yapılandırmaya göre değerlendirir (saf).
func etcdVerdict(c EtcdConfig, m etcdMetrics, prev float64, hasPrev bool, ping int64) Result {
	if !m.seen["etcd_server_has_leader"] {
		return Result{Up: false, PingMs: ping, Message: "etcd metriklerinde etcd_server_has_leader yok"}
	}
	if m.hasLeader != 1 {
		return Result{Up: false, PingMs: ping, Message: "etcd üyesi lider görmüyor (etcd_server_has_leader 0)"}
	}
	changes := 0
	if hasPrev && m.leaderChanges >= prev {
		changes = int(m.leaderChanges - prev)
		if c.MaxLeaderChanges > 0 && changes > c.MaxLeaderChanges {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("etcd: son denetimden beri %d lider değişimi (sınır %d)", changes, c.MaxLeaderChanges)}
		}
	}
	pct := -1.0
	if m.seen["etcd_mvcc_db_total_size_in_bytes"] && m.quota > 0 {
		pct = m.dbSize * 100 / m.quota
		if c.MaxDBPct > 0 && pct > float64(c.MaxDBPct) {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("etcd veritabanı kotanın %%%.1f kadarı dolu (sınır %%%d)", pct, c.MaxDBPct)}
		}
	} else if c.MaxDBPct > 0 {
		return Result{Up: false, PingMs: ping, Message: "etcd metriklerinde veritabanı boyutu ya da kota yok"}
	}
	var msg string
	switch {
	case changes > 0 && pct >= 0:
		msg = fmt.Sprintf("etcd sağlıklı, lider var; %d lider değişimi, veritabanı %%%.1f dolu", changes, pct)
	case changes > 0:
		msg = fmt.Sprintf("etcd sağlıklı, lider var; %d lider değişimi", changes)
	case pct >= 0:
		msg = fmt.Sprintf("etcd sağlıklı, lider var; veritabanı %%%.1f dolu", pct)
	default:
		msg = "etcd sağlıklı, lider var"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
