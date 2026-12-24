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

// Redpanda izleyicisi. Yönetim API'sinden (varsayılan 9644)
// GET /v1/cluster/health_overview okunur: kapalı düğüm sayısı max_down
// sınırını aşarsa, kurtarma kipinde düğüm varsa ya da denetleyici (controller)
// seçilmemişse down; lidersiz bölüm max_leaderless, eksik kopyalı bölüm
// max_under_replicated sınırını aşarsa down; min_nodes küme düğümü alt sınırı.
// admin_api_require_auth açıksa Basic kimlik (SCRAM kullanıcısı) gerekir.

type RedpandaConfig struct {
	URL                string `json:"url"` // ör. http://10.0.0.5:9644
	Username           string `json:"username,omitempty"`
	Password           string `json:"password,omitempty"`
	MaxDown            int    `json:"max_down,omitempty"`
	MaxLeaderless      int    `json:"max_leaderless,omitempty"`
	MaxUnderReplicated int    `json:"max_under_replicated,omitempty"`
	MinNodes           int    `json:"min_nodes,omitempty"`
	IgnoreTLS          bool   `json:"ignore_tls"`
}

type redpandaChecker struct{}

func init() { Register("redpanda", redpandaChecker{}) }

func (redpandaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RedpandaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "v1")
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("Redpanda yönetim API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Redpanda yönetim API adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Redpanda yönetim API adresinde sorgu ya da kimlik olmamalı")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("Kapalı düğüm sınırı 0-1000 arasında olmalı")
	}
	if c.MaxLeaderless < 0 || c.MaxLeaderless > 1000000 {
		return nil, invalid("Lidersiz bölüm sınırı 0-1000000 arasında olmalı")
	}
	if c.MaxUnderReplicated < 0 || c.MaxUnderReplicated > 1000000 {
		return nil, invalid("Eksik kopyalı bölüm sınırı 0-1000000 arasında olmalı")
	}
	if c.MinNodes < 0 || c.MinNodes > 1000 {
		return nil, invalid("Düğüm alt sınırı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (redpandaChecker) Target(raw json.RawMessage) string {
	var c RedpandaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// redpandaHealth /v1/cluster/health_overview yanıtı (gerekli alanlar).
type redpandaHealth struct {
	IsHealthy            *bool    `json:"is_healthy"`
	UnhealthyReasons     []string `json:"unhealthy_reasons"`
	ControllerID         *int     `json:"controller_id"`
	AllNodes             []int    `json:"all_nodes"`
	NodesDown            []int    `json:"nodes_down"`
	HighDiskNodes        []int    `json:"high_disk_usage_nodes"`
	NodesInRecovery      []int    `json:"nodes_in_recovery_mode"`
	LeaderlessCount      *int     `json:"leaderless_count"`
	LeaderlessParts      []any    `json:"leaderless_partitions"`
	UnderReplicatedCount *int     `json:"under_replicated_count"`
	UnderReplicatedParts []any    `json:"under_replicated_partitions"`
}

func redpandaCount(n *int, list []any) int {
	if n != nil {
		return *n
	}
	return len(list)
}

func redpandaNodes(ids []int) string {
	if len(ids) > 5 {
		ids = ids[:5]
	}
	s := make([]string, len(ids))
	for i, id := range ids {
		s[i] = fmt.Sprint(id)
	}
	return strings.Join(s, ", ")
}

// redpandaVerdict sağlık özetini değerlendirir (saf).
func redpandaVerdict(c RedpandaConfig, h redpandaHealth, ping int64) Result {
	leaderless := redpandaCount(h.LeaderlessCount, h.LeaderlessParts)
	under := redpandaCount(h.UnderReplicatedCount, h.UnderReplicatedParts)
	var bad []string
	if h.ControllerID != nil && *h.ControllerID < 0 {
		bad = append(bad, "denetleyici (controller) seçilmemiş")
	}
	if len(h.NodesDown) > c.MaxDown {
		bad = append(bad, fmt.Sprintf("kapalı düğüm %d (en çok %d): %s", len(h.NodesDown), c.MaxDown, redpandaNodes(h.NodesDown)))
	}
	if len(h.NodesInRecovery) > 0 {
		bad = append(bad, fmt.Sprintf("kurtarma kipinde düğüm: %s", redpandaNodes(h.NodesInRecovery)))
	}
	if leaderless > c.MaxLeaderless {
		bad = append(bad, fmt.Sprintf("lidersiz bölüm %d (en çok %d)", leaderless, c.MaxLeaderless))
	}
	if under > c.MaxUnderReplicated {
		bad = append(bad, fmt.Sprintf("eksik kopyalı bölüm %d (en çok %d)", under, c.MaxUnderReplicated))
	}
	if c.MinNodes > 0 && len(h.AllNodes) < c.MinNodes {
		bad = append(bad, fmt.Sprintf("küme düğümü %d (en az %d)", len(h.AllNodes), c.MinNodes))
	}
	if len(bad) > 0 {
		if len(h.HighDiskNodes) > 0 {
			bad = append(bad, fmt.Sprintf("diski dolmak üzere olan düğüm: %s", redpandaNodes(h.HighDiskNodes)))
		}
		return Result{Up: false, PingMs: ping, Message: "Redpanda: " + strings.Join(bad, "; ")}
	}
	msg := fmt.Sprintf("Redpanda sağlıklı: %d düğüm, kapalı %d, lidersiz bölüm %d, eksik kopyalı bölüm %d", len(h.AllNodes), len(h.NodesDown), leaderless, under)
	// Disk uyarısı tek başına kesinti değildir (yazma sürer) ama hep görünür.
	if len(h.HighDiskNodes) > 0 {
		return Result{Up: true, PingMs: ping, Message: msg + "; " + fmt.Sprintf("diski dolmak üzere olan düğüm: %s", redpandaNodes(h.HighDiskNodes))}
	}
	if h.IsHealthy != nil && !*h.IsHealthy && len(h.UnderReplicatedParts)+len(h.LeaderlessParts)+len(h.NodesDown) == 0 && len(h.UnhealthyReasons) > 0 {
		msg += " (küme bildirimi: " + strings.Join(h.UnhealthyReasons, ", ") + ")"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

func (redpandaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RedpandaConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/v1/cluster/health_overview", nil)
	if err != nil {
		return down(err.Error())
	}
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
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
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
	}
	switch code := resp.StatusCode; {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Redpanda kimliği reddedildi (HTTP %d): admin_api_require_auth açıksa süper kullanıcı adı ve parolası gerekir", code)}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Yanıt Redpanda yönetim API'si gibi görünmüyor (HTTP 404): adres yönetim API'si olmalı (varsayılan 9644), Kafka portu değil"}
	case code == http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: "Redpanda hazır değil (HTTP 503)"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Redpanda yönlendirdi (HTTP %d): adres https:// ya da doğru yönetim API adresi olmalı", code)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Redpanda yanıtı HTTP %d", code)}
	}
	var h redpandaHealth
	if err := json.Unmarshal(body, &h); err != nil || h.IsHealthy == nil {
		return Result{Up: false, PingMs: ping, Message: "Redpanda yanıtı okunamadı"}
	}
	return redpandaVerdict(c, h, ping)
}
