package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// PowerDNS: GET <adres>/api/v1/servers/<sunucu>/statistics (X-API-Key) okur.
// Authoritative (udp-queries, servfail-packets, latency) ve Recursor
// (questions, servfail-answers, qa-latency) sayaçları kendiliğinden ayırt
// edilir. SERVFAIL oranı iki denetim arasındaki farktan (ilk denetimde
// açılıştan beri toplamdan) hesaplanır; max_servfail_pct aşılırsa down.
// Ortalama yanıt süresi max_latency_ms'i aşarsa down.

type PowerDNSConfig struct {
	URL            string  `json:"url"` // ör. http://ns1.example.com:8081
	ServerID       string  `json:"server_id,omitempty"`
	APIKey         string  `json:"api_key,omitempty"`
	MaxServfailPct float64 `json:"max_servfail_pct"`
	MaxLatencyMs   float64 `json:"max_latency_ms"`
	IgnoreTLS      bool    `json:"ignore_tls"`
}

type powerdnsChecker struct{}

func init() { Register("powerdns", powerdnsChecker{}) }

var pdnsServerRe = regexp.MustCompile(`^[A-Za-z0-9._-]{1,64}$`)

func (powerdnsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PowerDNSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("PowerDNS adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("PowerDNS adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(u.Path, "/api") {
		return nil, invalid("PowerDNS adresi sorgu, kimlik ya da /api yolu içermemeli")
	}
	c.URL = u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/")
	c.ServerID = strings.TrimSpace(c.ServerID)
	if c.ServerID == "" {
		c.ServerID = "localhost"
	}
	if !pdnsServerRe.MatchString(c.ServerID) {
		return nil, invalid("PowerDNS sunucu kimliği geçersiz")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("API anahtarı geçersiz")
	}
	if c.MaxServfailPct < 0 || c.MaxServfailPct > 100 {
		return nil, invalid("SERVFAIL oranı sınırı 0-100 arasında olmalı")
	}
	if c.MaxLatencyMs < 0 || c.MaxLatencyMs > 60000 {
		return nil, invalid("Gecikme sınırı 0-60000 ms arasında olmalı")
	}
	return encode(c), nil
}

func (powerdnsChecker) Target(raw json.RawMessage) string {
	var c PowerDNSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type pdnsStat struct {
	Name  string          `json:"name"`
	Type  string          `json:"type"`
	Value json.RawMessage `json:"value"`
}

// pdnsCounters iki denetim arasında saklanan sayaçlar.
type pdnsCounters struct {
	Queries, Servfail, Uptime float64
}

// pdnsSnap tek yanıttan çıkarılan değerler.
type pdnsSnap struct {
	Recursor  bool
	Counters  pdnsCounters
	LatencyUs float64
	HasLat    bool
}

var pdnsSeen sync.Map

func pdnsParse(b []byte) (pdnsSnap, bool) {
	var items []pdnsStat
	if json.Unmarshal(b, &items) != nil {
		return pdnsSnap{}, false
	}
	vals := map[string]float64{}
	for _, it := range items {
		if it.Type != "" && it.Type != "StatisticItem" {
			continue
		}
		var s string
		if json.Unmarshal(it.Value, &s) != nil {
			continue
		}
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			vals[it.Name] = f
		}
	}
	var s pdnsSnap
	if q, ok := vals["questions"]; ok {
		s.Recursor = true
		s.Counters = pdnsCounters{Queries: q, Servfail: vals["servfail-answers"], Uptime: vals["uptime"]}
		s.LatencyUs, s.HasLat = vals["qa-latency"]
		return s, true
	}
	if q, ok := vals["udp-queries"]; ok {
		s.Counters = pdnsCounters{Queries: q + vals["tcp-queries"], Servfail: vals["servfail-packets"], Uptime: vals["uptime"]}
		s.LatencyUs, s.HasLat = vals["latency"]
		return s, true
	}
	return s, false
}

func (powerdnsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PowerDNSConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/servers/"+url.PathEscape(c.ServerID)+"/statistics?includerings=false", nil)
	if err != nil {
		return down(err.Error())
	}
	if c.APIKey != "" {
		req.Header.Set("X-API-Key", c.APIKey)
	}
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch resp.StatusCode {
	case http.StatusUnauthorized, http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PowerDNS API anahtarını reddetti (HTTP %d)", resp.StatusCode)}
	case http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PowerDNS sunucusu bulunamadı: %s (HTTP 404); webserver ve api açık mı?", c.ServerID)}
	}
	snap, ok := pdnsParse(b)
	if resp.StatusCode != http.StatusOK || !ok {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt PowerDNS istatistik ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	var prev *pdnsCounters
	if p, had := pdnsSeen.Swap(c.URL+"|"+c.ServerID, snap.Counters); had {
		pc := p.(pdnsCounters)
		prev = &pc
	}
	return pdnsVerdict(c, snap, prev, ping)
}

// pdnsVerdict yanıtı yapılandırmaya göre değerlendirir (saf). prev önceki
// denetimin sayaçlarıdır; yoksa ya da sayaç sıfırlandıysa açılıştan beri
// toplam kullanılır.
func pdnsVerdict(c PowerDNSConfig, s pdnsSnap, prev *pdnsCounters, ping int64) Result {
	kind := "Authoritative"
	if s.Recursor {
		kind = "Recursor"
	}
	q, sf := s.Counters.Queries, s.Counters.Servfail
	window := false
	if prev != nil && q >= prev.Queries && sf >= prev.Servfail && s.Counters.Uptime >= prev.Uptime {
		q, sf = q-prev.Queries, sf-prev.Servfail
		window = true
	}
	pct := -1.0
	if q > 0 {
		pct = sf / q * 100
	}
	lat := s.LatencyUs / 1000
	if c.MaxServfailPct > 0 && pct > c.MaxServfailPct {
		if window {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PowerDNS %s: son denetimden beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", kind, pct, c.MaxServfailPct, sf, q)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PowerDNS %s: açılıştan beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", kind, pct, c.MaxServfailPct, sf, q)}
	}
	if c.MaxLatencyMs > 0 && s.HasLat && lat > c.MaxLatencyMs {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PowerDNS %s: ortalama yanıt %.1f ms (sınır %s ms)", kind, lat, strconv.FormatFloat(c.MaxLatencyMs, 'f', -1, 64))}
	}
	msg := fmt.Sprintf("PowerDNS %s: %.0f sorgu", kind, q)
	if window {
		msg = fmt.Sprintf("PowerDNS %s: son denetimden beri %.0f sorgu", kind, q)
	}
	if pct >= 0 {
		msg += "; " + fmt.Sprintf("SERVFAIL %%%.2f", pct)
	}
	if s.HasLat {
		msg += "; " + fmt.Sprintf("ortalama yanıt %.1f ms", lat)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
