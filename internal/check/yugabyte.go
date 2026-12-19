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

// YugabyteDB izleyicisi. yb-master web arayüzünün (varsayılan 7000)
// GET /api/v1/health-check ucu okunur: dead_nodes sayısı max_dead'i,
// under_replicated_tablets sayısı max_under_replicated'ı aşarsa down;
// leaderless_tablets (yeni sürümler) doluysa down. Lider olmayan master
// lidere yönlendirir; en çok 3 yönlendirme izlenir.

type YugabyteConfig struct {
	URL                string `json:"url"` // ör. http://10.0.0.5:7000
	MaxDead            int    `json:"max_dead,omitempty"`
	MaxUnderReplicated int    `json:"max_under_replicated,omitempty"`
	IgnoreTLS          bool   `json:"ignore_tls"`
}

type yugabyteChecker struct{}

func init() { Register("yugabyte", yugabyteChecker{}) }

func (yugabyteChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c YugabyteConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("YugabyteDB master adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("YugabyteDB adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("YugabyteDB adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxDead < 0 || c.MaxDead > 10000 || c.MaxUnderReplicated < 0 || c.MaxUnderReplicated > 1000000 {
		return nil, invalid("YugabyteDB sınırları geçersiz")
	}
	return encode(c), nil
}

func (yugabyteChecker) Target(raw json.RawMessage) string {
	var c YugabyteConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type yugabyteHealth struct {
	DeadNodes              []string `json:"dead_nodes"`
	UnderReplicatedTablets []string `json:"under_replicated_tablets"`
	LeaderlessTablets      []string `json:"leaderless_tablets"`
	MostRecentUptime       *int64   `json:"most_recent_uptime"`
	Error                  string   `json:"error"`
}

// yugabyteVerdict sağlık yanıtını değerlendirir (saf).
func yugabyteVerdict(c YugabyteConfig, h yugabyteHealth) (bool, string) {
	var bad []string
	if n := len(h.DeadNodes); n > c.MaxDead {
		bad = append(bad, fmt.Sprintf("kapalı düğüm %d (en çok %d): %s", n, c.MaxDead, ollamaFirst(h.DeadNodes)))
	}
	if n := len(h.LeaderlessTablets); n > 0 {
		bad = append(bad, fmt.Sprintf("lidersiz tablet %d", n))
	}
	if n := len(h.UnderReplicatedTablets); n > c.MaxUnderReplicated {
		bad = append(bad, fmt.Sprintf("eksik kopyalı tablet %d (en çok %d)", n, c.MaxUnderReplicated))
	}
	if len(bad) > 0 {
		return false, "YugabyteDB: " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("YugabyteDB sağlıklı: kapalı düğüm %d, eksik kopyalı tablet %d", len(h.DeadNodes), len(h.UnderReplicatedTablets))
}

func (yugabyteChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c YugabyteConfig
	json.Unmarshal(raw, &c)
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 3 {
				return http.ErrUseLastResponse
			}
			return nil
		},
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/health-check", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	switch code := resp.StatusCode; {
	case code == http.StatusNotFound:
		return fail("Yanıt YugabyteDB master gibi görünmüyor (HTTP 404): adres yb-master web adresi olmalı (varsayılan 7000)")
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("YugabyteDB erişimi reddetti (HTTP %d)", code))
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("YugabyteDB yönlendirdi (HTTP %d): adres yanlış olabilir", code))
	}
	var h yugabyteHealth
	jerr := json.Unmarshal(body, &h)
	if jerr == nil && h.Error != "" {
		return fail(fmt.Sprintf("YugabyteDB hata verdi: %s", truncate(h.Error, 200)))
	}
	if resp.StatusCode != http.StatusOK {
		return fail(fmt.Sprintf("YugabyteDB yanıtı HTTP %d", resp.StatusCode))
	}
	if jerr != nil || (h.MostRecentUptime == nil && h.DeadNodes == nil && h.UnderReplicatedTablets == nil) {
		return fail("YugabyteDB yanıtı okunamadı")
	}
	up, msg := yugabyteVerdict(c, h)
	return Result{Up: up, PingMs: ping, Message: msg}
}
