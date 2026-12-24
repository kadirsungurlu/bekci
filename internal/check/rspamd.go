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

// Rspamd izleyicisi. Denetleyici (controller, varsayılan 11334) /stat ucu
// okunur; parola verilirse Password başlığıyla gönderilir (secure_ip dışından
// erişimde gerekir, yoksa 403). Yanıt alınamazsa ya da Rspamd /stat gibi
// görünmezse çalışmıyor sayılır. max_reject_pct: iki denetim arasında taranan
// iletilerin reject eylemi yüzdesi bu sınırı aşarsa çalışmıyor (yanlış pozitif
// dalgası, bozuk kural). Sayaçlar Rspamd yeniden başlayınca da korunur
// (kapanışta diske yazılır), yani toplam bütün geçmişi taşır: ilk denetimde
// yalnız gösterilir, sınırla karşılaştırılmaz. Sayaçlar gerilerse (stat_reset,
// silinen veri klasörü) sıfırdan başlanmış sayılır. min_scanned'dan az ileti
// taranmışsa oran değerlendirilmez.

type RspamdConfig struct {
	URL          string  `json:"url"` // ör. http://mail.example.com:11334
	Password     string  `json:"password,omitempty"`
	MaxRejectPct float64 `json:"max_reject_pct"`
	MinScanned   int     `json:"min_scanned"`
	IgnoreTLS    bool    `json:"ignore_tls"`
}

type rspamdChecker struct{}

func init() { Register("rspamd", rspamdChecker{}) }

func (rspamdChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RspamdConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Rspamd denetleyici adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Rspamd denetleyici adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Rspamd denetleyici adresinde sorgu ya da kimlik olmamalı")
	}
	if strings.ContainsAny(c.Password, "\r\n") || len(c.Password) > 500 {
		return nil, invalid("Geçersiz Rspamd parolası")
	}
	if c.MaxRejectPct < 0 || c.MaxRejectPct > 100 {
		return nil, invalid("Reddedilen oranı sınırı 0-100 arasında olmalı")
	}
	if c.MinScanned < 0 || c.MinScanned > 1000000 {
		return nil, invalid("En az taranan ileti 0-1000000 arasında olmalı")
	}
	return encode(c), nil
}

func (rspamdChecker) Target(raw json.RawMessage) string {
	var c RspamdConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type rspamdStat struct {
	Scanned  *float64           `json:"scanned"`
	Actions  map[string]float64 `json:"actions"`
	Version  string             `json:"version"`
	ReadOnly bool               `json:"read_only"`
}

type rspamdCounters struct {
	Scanned, Reject float64
}

var rspamdSeen sync.Map

// rspamdParse yanıttan sayaçları çıkarır (saf).
func rspamdParse(b []byte) (rspamdCounters, string, bool) {
	var s rspamdStat
	if json.Unmarshal(b, &s) != nil || s.Scanned == nil || s.Actions == nil {
		return rspamdCounters{}, "", false
	}
	return rspamdCounters{Scanned: *s.Scanned, Reject: s.Actions["reject"]}, s.Version, true
}

func (rspamdChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RspamdConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/stat", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	req.Header.Set("Accept", "application/json")
	if c.Password != "" {
		req.Header.Set("Password", c.Password)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusUnauthorized {
		if c.Password == "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rspamd parola istiyor (HTTP %d): parolayı yazın ya da panelin adresini secure_ip listesine ekleyin", resp.StatusCode)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rspamd parolayı kabul etmedi (HTTP %d)", resp.StatusCode)}
	}
	snap, ver, ok := rspamdParse(body)
	if resp.StatusCode != http.StatusOK || !ok {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Rspamd /stat ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	var prev *rspamdCounters
	if p, had := rspamdSeen.Swap(c.URL, snap); had {
		pc := p.(rspamdCounters)
		prev = &pc
	}
	return rspamdVerdict(c, snap, prev, ver, ping)
}

// rspamdVerdict sayaçları sınırla karşılaştırır (saf). prev önceki denetimdir;
// yoksa sınır değerlendirilmez, sayaçlar gerilediyse sıfırlanmış sayılıp yeni
// değerlerin kendisi kullanılır.
func rspamdVerdict(c RspamdConfig, s rspamdCounters, prev *rspamdCounters, ver string, ping int64) Result {
	if ver == "" {
		ver = "?"
	}
	n, rj := s.Scanned, s.Reject
	reset := prev != nil && (n < prev.Scanned || rj < prev.Reject)
	window := prev != nil && !reset
	if window {
		n, rj = n-prev.Scanned, rj-prev.Reject
	}
	pct := -1.0
	if n > 0 {
		pct = rj / n * 100
	}
	if prev != nil && c.MaxRejectPct > 0 && pct > c.MaxRejectPct && n >= float64(c.MinScanned) {
		if window {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rspamd %s: son denetimden beri reddedilen %%%.1f (sınır %%%.1f, %.0f/%.0f ileti)", ver, pct, c.MaxRejectPct, rj, n)}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Rspamd %s: sayaçlar sıfırlandığından beri reddedilen %%%.1f (sınır %%%.1f, %.0f/%.0f ileti)", ver, pct, c.MaxRejectPct, rj, n)}
	}
	msg := fmt.Sprintf("Rspamd %s: toplam %.0f ileti tarandı", ver, n)
	if window {
		msg = fmt.Sprintf("Rspamd %s: son denetimden beri %.0f ileti tarandı", ver, n)
	}
	if pct >= 0 {
		msg += "; " + fmt.Sprintf("reddedilen %%%.1f", pct)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
