package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Quickwit izleyicisi. GET /health/readyz (varsayılan 7280): 200 dışı (503
// hazır değil) down. check_cluster açıksa GET /api/v1/cluster okunur; hazır
// düğüm sayısı min_ready_nodes (0 = kapalı) altındaysa ya da ölü düğüm sayısı
// max_dead_nodes sınırını aşarsa down. Quickwit'te yerleşik kimlik yok; ters
// vekil için isteğe bağlı Bearer belirteci.

type QuickwitConfig struct {
	URL           string `json:"url"` // ör. http://10.0.0.5:7280
	CheckCluster  bool   `json:"check_cluster,omitempty"`
	MinReadyNodes int    `json:"min_ready_nodes"`
	MaxDeadNodes  int    `json:"max_dead_nodes"`
	Token         string `json:"token,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type quickwitChecker struct{}

func init() { Register("quickwit", quickwitChecker{}) }

func (quickwitChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c QuickwitConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "ui", "api", "health", "metrics")
	if c.URL == "" {
		return nil, invalid("Quickwit adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Quickwit adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MinReadyNodes < 0 || c.MinReadyNodes > 10000 {
		return nil, invalid("En az hazır düğüm 0-10000 arasında olmalı")
	}
	if c.MaxDeadNodes < 0 || c.MaxDeadNodes > 10000 {
		return nil, invalid("En çok ölü düğüm 0-10000 arasında olmalı")
	}
	if !c.CheckCluster {
		c.MinReadyNodes, c.MaxDeadNodes = 0, 0
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Quickwit belirteci geçersiz")
	}
	return encode(c), nil
}

func (quickwitChecker) Target(raw json.RawMessage) string {
	var c QuickwitConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// quickwitNodes düğüm listesini okur: sürüme göre dizge ya da {node_id} nesnesi.
type quickwitNodes []string

func (n *quickwitNodes) UnmarshalJSON(b []byte) error {
	var raw []json.RawMessage
	if err := json.Unmarshal(b, &raw); err != nil {
		return err
	}
	for _, r := range raw {
		var s string
		if json.Unmarshal(r, &s) == nil {
			*n = append(*n, s)
			continue
		}
		var o struct {
			NodeID string `json:"node_id"`
		}
		if err := json.Unmarshal(r, &o); err != nil {
			return err
		}
		*n = append(*n, o.NodeID)
	}
	return nil
}

type quickwitCluster struct {
	ClusterID  string         `json:"cluster_id"`
	ReadyNodes *quickwitNodes `json:"ready_nodes"`
	LiveNodes  quickwitNodes  `json:"live_nodes"`
	DeadNodes  quickwitNodes  `json:"dead_nodes"`
}

// quickwitClusterVerdict küme görünümünü değerlendirir (saf).
func quickwitClusterVerdict(c QuickwitConfig, cl quickwitCluster, ping int64) Result {
	ready := len(*cl.ReadyNodes)
	cl.DeadNodes = quickwitGoneNodes(cl)
	dead := len(cl.DeadNodes)
	if c.MinReadyNodes > 0 && ready < c.MinReadyNodes {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit hazır düğüm %d < %d", ready, c.MinReadyNodes) + quickwitDeadSuffix(cl.DeadNodes)}
	}
	if dead > c.MaxDeadNodes {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit ölü düğüm %d > %d", dead, c.MaxDeadNodes) + quickwitDeadSuffix(cl.DeadNodes)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Quickwit hazır: %d düğüm hazır, %d ölü", ready, dead)}
}

// quickwitGoneNodes gerçekten yok olan düğümleri verir: yeniden başlayan düğümün
// eski kuşağı uzun süre dead_nodes'ta kalır, aynı kimlik hazırsa sayılmaz.
func quickwitGoneNodes(cl quickwitCluster) quickwitNodes {
	var gone quickwitNodes
	for _, id := range cl.DeadNodes {
		if id != "" && (slices.Contains(*cl.ReadyNodes, id) || slices.Contains(gone, id)) {
			continue
		}
		gone = append(gone, id)
	}
	return gone
}

func quickwitDeadSuffix(dead quickwitNodes) string {
	if len(dead) == 0 {
		return ""
	}
	show := []string(dead)
	if len(show) > 5 {
		show = append(show[:5:5], "…")
	}
	return ": " + truncate(strings.Join(show, ", "), 300)
}

func (quickwitChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c QuickwitConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	code, hb, err := get("/health/readyz")
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit kimlik reddedildi (HTTP %d)", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Quickwit sağlık ucu bulunamadı (HTTP 404): adres Quickwit REST adresi olmalı"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit yönlendirdi (HTTP %d): adresi denetleyin", code)}
	case code == http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: "Quickwit hazır değil (HTTP 503)"}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit yanıtı HTTP %d", code)}
	}
	if htmlPage(hb) {
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("Quickwit")}
	}
	if !c.CheckCluster {
		return Result{Up: true, PingMs: ping, Message: "Quickwit hazır"}
	}
	code, body, err := get("/api/v1/cluster")
	if err != nil {
		return fail(err)
	}
	ping = time.Since(start).Milliseconds()
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Quickwit küme bilgisi HTTP %d", code)}
	}
	var cl quickwitCluster
	if err := json.Unmarshal(body, &cl); err != nil || cl.ReadyNodes == nil {
		return Result{Up: false, PingMs: ping, Message: "Quickwit küme bilgisi okunamadı"}
	}
	return quickwitClusterVerdict(c, cl, ping)
}
