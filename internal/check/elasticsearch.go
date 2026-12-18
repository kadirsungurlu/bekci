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

// Elasticsearch / OpenSearch izleyicisi: GET /_cluster/health.
//   - status red her zaman çalışmıyor; yellow yalnız yellow_ok seçiliyse kabul,
//   - max_unassigned > 0 ise atanmamış parça sayısı bunu aşınca çalışmıyor,
//   - min_nodes > 0 ise düğüm sayısı bunun altına düşünce çalışmıyor.
// Kimlik: API anahtarı (Authorization: ApiKey) ya da kullanıcı adı + parola (Basic).
// En küçük yetki Elasticsearch'te `monitor` küme yetkisi, OpenSearch'te cluster_monitor.

type ElasticsearchConfig struct {
	URL           string `json:"url"` // ör. https://es.example.com:9200
	Username      string `json:"username"`
	Password      string `json:"password"`
	APIKey        string `json:"api_key"` // base64 kodlu id:anahtar (Kibana'nın "encoded" değeri)
	YellowOK      bool   `json:"yellow_ok"`
	MaxUnassigned int    `json:"max_unassigned"` // 0 = denetlenmez
	MinNodes      int    `json:"min_nodes"`      // 0 = denetlenmez
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type elasticsearchChecker struct{}

func init() { Register("elasticsearch", elasticsearchChecker{}) }

func (elasticsearchChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ElasticsearchConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Küme adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Küme adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Küme adresi sorgu, parça ya da kullanıcı bilgisi içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey != "" && c.Username != "" {
		return nil, invalid("API anahtarı ile kullanıcı adı birlikte kullanılamaz")
	}
	if len(c.APIKey) > 512 || strings.ContainsAny(c.APIKey, " \r\n\t") {
		return nil, invalid("API anahtarı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MaxUnassigned < 0 || c.MaxUnassigned > 1000000 || c.MinNodes < 0 || c.MinNodes > 10000 {
		return nil, invalid("Parça ve düğüm sınırları 0 ile 1000000 / 10000 arasında olmalı")
	}
	return encode(c), nil
}

func (elasticsearchChecker) Target(raw json.RawMessage) string {
	var c ElasticsearchConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type esHealth struct {
	ClusterName     string  `json:"cluster_name"`
	Status          string  `json:"status"`
	TimedOut        bool    `json:"timed_out"`
	Nodes           int     `json:"number_of_nodes"`
	DataNodes       int     `json:"number_of_data_nodes"`
	Unassigned      int     `json:"unassigned_shards"`
	Relocating      int     `json:"relocating_shards"`
	Initializing    int     `json:"initializing_shards"`
	ActiveShardsPct float64 `json:"active_shards_percent_as_number"`
	PendingTasks    int     `json:"number_of_pending_tasks"`
}

func (elasticsearchChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ElasticsearchConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/_cluster/health", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch {
	case c.APIKey != "":
		req.Header.Set("Authorization", "ApiKey "+c.APIKey)
	case c.Username != "":
		req.SetBasicAuth(c.Username, c.Password)
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	switch resp.StatusCode {
	case http.StatusOK:
	case http.StatusUnauthorized:
		return Result{Up: false, PingMs: ping, Message: "Kimlik doğrulama başarısız (kullanıcı adı, parola ya da API anahtarı)"}
	case http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: "Kullanıcının yetkisi yok (en az monitor küme yetkisi gerekli)"}
	default:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Beklenmeyen HTTP yanıtı: %d", resp.StatusCode)}
	}
	var h esHealth
	if json.Unmarshal(body, &h) != nil || h.Status == "" {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Elasticsearch küme sağlığı gibi görünmüyor"}
	}
	return esVerdict(c, h, ping)
}

// esVerdict küme sağlığı yanıtını yapılandırmaya göre değerlendirir (saf).
func esVerdict(c ElasticsearchConfig, h esHealth, ping int64) Result {
	name := h.ClusterName
	if name == "" {
		name = "?"
	}
	st := strings.ToLower(h.Status)
	switch {
	case st == "red":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme %s kırmızı: %d atanmamış parça, etkin parça %%%.1f", name, h.Unassigned, h.ActiveShardsPct)}
	case st == "yellow" && !c.YellowOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme %s sarı: %d atanmamış parça (kopyalar yerleşmemiş)", name, h.Unassigned)}
	case st != "green" && st != "yellow":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme %s bilinmeyen durumda: %s", name, h.Status)}
	}
	if c.MaxUnassigned > 0 && h.Unassigned > c.MaxUnassigned {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme %s: %d atanmamış parça, sınır %d", name, h.Unassigned, c.MaxUnassigned)}
	}
	if c.MinNodes > 0 && h.Nodes < c.MinNodes {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Küme %s: %d düğüm, en az %d gerekli", name, h.Nodes, c.MinNodes)}
	}
	if st == "yellow" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Küme %s sarı: %d düğüm, %d atanmamış parça", name, h.Nodes, h.Unassigned)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Küme %s yeşil: %d düğüm, %d atanmamış parça", name, h.Nodes, h.Unassigned)}
}
