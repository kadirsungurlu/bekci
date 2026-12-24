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

// Camunda 8 / Zeebe izleyicisi. Ağ geçidinin REST API'sinden (varsayılan
// 8080) GET /v2/topology okunur; 8.5 ve öncesinde /v1/topology denenir.
// Broker yoksa ya da beklenen broker sayısından (min_brokers, 0 ise
// clusterSize) azsa down; healthy olmayan bölüm kopyası (unhealthy/dead)
// max_unhealthy sınırını aşarsa down; lideri olmayan bölüm down.
// Kimlik: isteğe bağlı Bearer belirteci (OIDC) ya da Basic.

type ZeebeConfig struct {
	URL          string `json:"url"` // ör. http://zeebe-gateway:8080
	Token        string `json:"token,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	MinBrokers   int    `json:"min_brokers,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type zeebeChecker struct{}

func init() { Register("zeebe", zeebeChecker{}) }

func (zeebeChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ZeebeConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/v2/topology", "/v1/topology", "/v2", "/v1")
	c.Token = strings.TrimSpace(c.Token)
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("Zeebe ağ geçidi adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Zeebe adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Zeebe adresinde sorgu ya da kimlik olmamalı")
	}
	if c.Token != "" && c.Username != "" {
		return nil, invalid("Belirteç ve kullanıcı adı birlikte verilemez")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MinBrokers < 0 || c.MinBrokers > 1000 {
		return nil, invalid("Broker sayısı 0-1000 arasında olmalı")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100000 {
		return nil, invalid("Sağlıksız bölüm sınırı 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (zeebeChecker) Target(raw json.RawMessage) string {
	var c ZeebeConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type zeebeTopology struct {
	Brokers []struct {
		NodeID     int    `json:"nodeId"`
		Host       string `json:"host"`
		Version    string `json:"version"`
		Partitions []struct {
			PartitionID int    `json:"partitionId"`
			Role        string `json:"role"`
			Health      string `json:"health"`
		} `json:"partitions"`
	} `json:"brokers"`
	ClusterSize     int    `json:"clusterSize"`
	PartitionsCount int    `json:"partitionsCount"`
	GatewayVersion  string `json:"gatewayVersion"`
}

// zeebeVerdict sonucu üretir (saf).
func zeebeVerdict(c ZeebeConfig, t zeebeTopology, ping int64) Result {
	ver := t.GatewayVersion
	if ver == "" && len(t.Brokers) > 0 {
		ver = t.Brokers[0].Version
	}
	if len(t.Brokers) == 0 {
		return Result{Up: false, PingMs: ping, Message: "Zeebe: ağ geçidi hiçbir broker görmüyor"}
	}
	var bad []string
	want := c.MinBrokers
	if want == 0 {
		want = t.ClusterSize
	}
	if len(t.Brokers) < want {
		bad = append(bad, fmt.Sprintf("broker %d/%d", len(t.Brokers), want))
	}
	unhealthy := 0
	var sick []string
	leaders := map[int]bool{}
	seen := map[int]bool{}
	for _, b := range t.Brokers {
		for _, p := range b.Partitions {
			seen[p.PartitionID] = true
			if strings.EqualFold(p.Role, "leader") {
				leaders[p.PartitionID] = true
			}
			if h := strings.ToLower(p.Health); h != "" && h != "healthy" {
				unhealthy++
				if len(sick) < 5 {
					sick = append(sick, fmt.Sprintf("bölüm %d broker %d %s", p.PartitionID, b.NodeID, h))
				}
			}
		}
	}
	if unhealthy > c.MaxUnhealthy {
		bad = append(bad, fmt.Sprintf("sağlıksız bölüm kopyası %d (en çok %d): %s", unhealthy, c.MaxUnhealthy, strings.Join(sick, ", ")))
	}
	parts := t.PartitionsCount
	if parts == 0 {
		parts = len(seen)
	}
	var noLeader []int
	for id := 1; id <= parts; id++ {
		if !leaders[id] {
			noLeader = append(noLeader, id)
		}
	}
	for id := range seen {
		if id > parts && !leaders[id] {
			noLeader = append(noLeader, id)
		}
	}
	if len(noLeader) > 0 {
		sort.Ints(noLeader)
		s := make([]string, 0, 5)
		for i, id := range noLeader {
			if i == 5 {
				break
			}
			s = append(s, fmt.Sprint(id))
		}
		bad = append(bad, fmt.Sprintf("lideri olmayan bölüm %d: %s", len(noLeader), strings.Join(s, ", ")))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Zeebe: " + strings.Join(bad, "; ")}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Zeebe sağlıklı (%s): %d broker, %d bölüm", ver, len(t.Brokers), parts)}
}

func (zeebeChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ZeebeConfig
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
	get := func(path string, v any) (*Result, int) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r, 0
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		} else if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return &r, 0
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		ping := time.Since(start).Milliseconds()
		if err != nil {
			return &Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}, 0
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			return nil, code
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zeebe kimlik bilgisi reddedildi ya da yetkisi yetmiyor (HTTP %d)", code)}, code
		case code >= 300 && code < 400:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zeebe yönlendirdi (HTTP %d): kimlik doğrulama gerekiyor ya da adres yanlış", code)}, code
		case code != http.StatusOK:
			return &Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Zeebe yanıtı HTTP %d", code)}, code
		}
		if err := json.Unmarshal(body, v); err != nil {
			return &Result{Up: false, PingMs: ping, Message: "Zeebe yanıtı okunamadı"}, resp.StatusCode
		}
		return nil, resp.StatusCode
	}
	var t zeebeTopology
	r, code := get("/v2/topology", &t)
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		if r, code = get("/v1/topology", &t); r != nil {
			return *r
		}
		if code == http.StatusNotFound {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt Zeebe ağ geçidi gibi görünmüyor (HTTP 404): adres ağ geçidinin REST adresi olmalı (varsayılan 8080, gRPC 26500 değil)"}
		}
	}
	if t.Brokers == nil && t.ClusterSize == 0 && t.GatewayVersion == "" {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Zeebe yanıtı okunamadı"}
	}
	return zeebeVerdict(c, t, time.Since(start).Milliseconds())
}
