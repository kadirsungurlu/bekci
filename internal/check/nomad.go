package check

import (
	"context"
	"crypto/tls"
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

// Nomad izleyicisi: önce GET /v1/status/leader (boş dize = kümede lider yok,
// Raft çoğunluğu kaybolmuş), sonra GET /v1/nodes ile istemci düğümlerini sayar.
// Durumu ready olmayan düğüm (down, disconnected, initializing) sağlıksızdır;
// count_ineligible açıksa boşaltılan (drain) ya da zamanlamaya kapalı düğüm de
// sayılır. Veri merkezi süzgeci verilirse yalnız o veri merkezlerinin düğümleri.
// ACL açık kümelerde X-Nomad-Token gönderilir (node:read yeterli).

type NomadConfig struct {
	URL             string `json:"url"` // ör. http://nomad.example.com:4646
	Token           string `json:"token,omitempty"`
	Datacenters     string `json:"datacenters,omitempty"` // virgülle ayrılmış
	MaxDown         int    `json:"max_down"`
	CountIneligible bool   `json:"count_ineligible,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type nomadChecker struct{}

func init() { Register("nomad", nomadChecker{}) }

func (nomadChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NomadConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Nomad adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Nomad adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Nomad adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Token = strings.TrimSpace(c.Token)
	if strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("ACL belirteci geçersiz")
	}
	var dcs []string
	for _, s := range strings.Split(c.Datacenters, ",") {
		if s = strings.TrimSpace(s); s != "" {
			dcs = append(dcs, s)
		}
	}
	if len(dcs) > 50 {
		return nil, invalid("En çok 50 veri merkezi adı girilebilir")
	}
	c.Datacenters = strings.Join(dcs, ",")
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Sağlıksız düğüm sınırı 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (nomadChecker) Target(raw json.RawMessage) string {
	var c NomadConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type nomadNode struct {
	Name                  string `json:"Name"`
	Datacenter            string `json:"Datacenter"`
	Status                string `json:"Status"`
	Drain                 bool   `json:"Drain"`
	SchedulingEligibility string `json:"SchedulingEligibility"`
}

func (nomadChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NomadConfig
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
		if c.Token != "" {
			req.Header.Set("X-Nomad-Token", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/v1/status/leader")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nomad belirteci reddetti (HTTP %d): ACL belirteci gerekli ya da yetkisiz", code)}
	}
	var leader string
	if code != http.StatusOK || json.Unmarshal(body, &leader) != nil {
		if code == http.StatusInternalServerError && strings.Contains(strings.ToLower(string(body)), "no cluster leader") {
			return Result{Up: false, PingMs: ping, Message: "Nomad kümesinde lider yok (Raft çoğunluğu kaybolmuş olabilir)"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Nomad API'si gibi görünmüyor (HTTP %d)", code)}
	}
	if leader == "" {
		return Result{Up: false, PingMs: ping, Message: "Nomad kümesinde lider yok (Raft çoğunluğu kaybolmuş olabilir)"}
	}
	code, body, err = get("/v1/nodes")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nomad belirteci reddetti (HTTP %d): ACL belirteci gerekli ya da yetkisiz", code)}
	}
	var nodes []nomadNode
	if code != http.StatusOK || json.Unmarshal(body, &nodes) != nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nomad düğüm listesi okunamadı (HTTP %d)", code)}
	}
	return nomadVerdict(c, leader, nodes, ping)
}

// nomadVerdict lider ve düğüm listesini yapılandırmaya göre değerlendirir (saf).
func nomadVerdict(c NomadConfig, leader string, nodes []nomadNode, ping int64) Result {
	want := map[string]bool{}
	for _, s := range strings.Split(c.Datacenters, ",") {
		if s != "" {
			want[s] = true
		}
	}
	total := 0
	var bad []string
	for _, n := range nodes {
		if len(want) > 0 && !want[n.Datacenter] {
			continue
		}
		total++
		state := ""
		if n.Status != "ready" {
			state = n.Status
			if state == "" {
				state = "?"
			}
		} else if c.CountIneligible && n.Drain {
			state = "drain"
		} else if c.CountIneligible && n.SchedulingEligibility == "ineligible" {
			state = "ineligible"
		}
		if state != "" {
			bad = append(bad, n.Name+" ("+state+")")
		}
	}
	if total == 0 {
		if len(want) > 0 {
			return Result{Up: false, PingMs: ping, Message: "Nomad: süzgece uyan düğüm yok (veri merkezi adlarını denetleyin)"}
		}
		return Result{Up: false, PingMs: ping, Message: "Nomad kümesinde istemci düğümü yok"}
	}
	if len(bad) == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Nomad lider %s; %d düğüm hazır", leader, total)}
	}
	sort.Strings(bad)
	n := len(bad)
	more := ""
	if n > 5 {
		more = fmt.Sprintf(" (+%d)", n-5)
		bad = bad[:5]
	}
	list := strings.Join(bad, ", ") + more
	if n > c.MaxDown {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Nomad: %d/%d düğüm sağlıksız (sınır %d): %s", n, total, c.MaxDown, list)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Nomad lider %s; %d/%d düğüm sağlıksız, sınır içinde: %s", leader, n, total, list)}
}
