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

// BIND izleyicisi: istatistik kanalından (statistics-channels, genelde 8053)
// GET /json/v1/server okunur. Sorgu sayısı nsstats Requestv4 + Requestv6,
// SERVFAIL nsstats QrySERVFAIL (yoksa rcodes SERVFAIL) sayacıdır. Oran iki
// denetim arasındaki farktan hesaplanır; ilk denetimde ya da sunucu yeniden
// başlayınca (boot-time değişir, sayaç geriler) açılıştan beri toplam
// kullanılır. max_servfail_pct aşılırsa down. Sıfır sayaçlar yanıtta yer
// almaz, 0 sayılır. JSON çıktısı json-c ile derlenmiş BIND ister (yoksa 404).

type BINDConfig struct {
	URL            string  `json:"url"` // ör. http://ns1.example.com:8053
	MaxServfailPct float64 `json:"max_servfail_pct"`
	IgnoreTLS      bool    `json:"ignore_tls"`
}

type bindChecker struct{}

func init() { Register("bind", bindChecker{}) }

func (bindChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BINDConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("BIND istatistik adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("BIND istatistik adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("BIND istatistik adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	if c.MaxServfailPct < 0 || c.MaxServfailPct > 100 {
		return nil, invalid("SERVFAIL oranı sınırı 0-100 arasında olmalı")
	}
	return encode(c), nil
}

func (bindChecker) Target(raw json.RawMessage) string {
	var c BINDConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type bindStats struct {
	Version  *string            `json:"json-stats-version"`
	BootTime string             `json:"boot-time"`
	BINDVer  string             `json:"version"`
	NSStats  map[string]float64 `json:"nsstats"`
	RCodes   map[string]float64 `json:"rcodes"`
}

type bindCounters struct {
	Boot              string
	Queries, Servfail float64
}

var bindSeen sync.Map

// bindParse yanıttan sayaçları çıkarır (saf).
func bindParse(b []byte) (bindCounters, string, bool) {
	var s bindStats
	if json.Unmarshal(b, &s) != nil || (s.Version == nil && s.BootTime == "") {
		return bindCounters{}, "", false
	}
	c := bindCounters{Boot: s.BootTime, Queries: s.NSStats["Requestv4"] + s.NSStats["Requestv6"]}
	if v, ok := s.NSStats["QrySERVFAIL"]; ok {
		c.Servfail = v
	} else {
		c.Servfail = s.RCodes["SERVFAIL"]
	}
	return c, s.BINDVer, true
}

func (bindChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BINDConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/json/v1/server", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if resp.StatusCode == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: "BIND JSON istatistiği bulunamadı (HTTP 404): BIND json-c desteğiyle derlenmiş ve statistics-channels açık olmalı"}
	}
	snap, ver, ok := bindParse(body)
	if resp.StatusCode != http.StatusOK || !ok {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt BIND /json/v1/server ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	var prev *bindCounters
	if p, had := bindSeen.Swap(c.URL, snap); had {
		pc := p.(bindCounters)
		prev = &pc
	}
	return bindVerdict(c, snap, prev, ver, ping)
}

// bindVerdict sayaçları sınırla karşılaştırır (saf). prev önceki denetimdir;
// yoksa ya da sunucu yeniden başladıysa açılıştan beri toplam kullanılır.
func bindVerdict(c BINDConfig, s bindCounters, prev *bindCounters, ver string, ping int64) Result {
	if ver == "" {
		ver = "?"
	}
	q, sf := s.Queries, s.Servfail
	window := false
	if prev != nil && prev.Boot == s.Boot && q >= prev.Queries && sf >= prev.Servfail {
		q, sf = q-prev.Queries, sf-prev.Servfail
		window = true
	}
	pct := -1.0
	if q > 0 {
		pct = sf / q * 100
	}
	if c.MaxServfailPct > 0 && pct > c.MaxServfailPct {
		if window {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("BIND %s: son denetimden beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", ver, pct, c.MaxServfailPct, sf, q)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("BIND %s: açılıştan beri SERVFAIL %%%.2f (sınır %%%.2f, %.0f/%.0f sorgu)", ver, pct, c.MaxServfailPct, sf, q)}
	}
	msg := fmt.Sprintf("BIND %s: %.0f sorgu", ver, q)
	if window {
		msg = fmt.Sprintf("BIND %s: son denetimden beri %.0f sorgu", ver, q)
	}
	if pct >= 0 {
		msg += "; " + fmt.Sprintf("SERVFAIL %%%.2f", pct)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
