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

// EMQX izleyicisi (5.x). GET <adres>/api/v5/nodes, API anahtarı ve gizli
// anahtar Basic kimlik olarak gider. node_status "running" olmayan düğüm
// sayısı max_stopped sınırını aşarsa down, ilk 5 düğüm adı iletide. Toplam
// canlı bağlantı (live_connections, yoksa connections) iletide; max_connections
// (kapasite, 0 kapalı) verilirse yüzdesi hesaplanır ve max_conn_pct (90)
// aşılırsa down. Sürüm ilk düğümden iletiye eklenir. Yalnız okuma;
// yönlendirme izlenmez, gizli anahtar iletiye girmez.

type EMQXConfig struct {
	URL            string `json:"url"`
	APIKey         string `json:"api_key"`
	SecretKey      string `json:"secret_key"`
	MaxStopped     int    `json:"max_stopped"`
	MaxConnections int    `json:"max_connections"`
	MaxConnPct     int    `json:"max_conn_pct"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type emqxChecker struct{}

func init() { Register("emqx", emqxChecker{}) }

func (emqxChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := EMQXConfig{MaxConnPct: -1}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/api/v5"), "/")
	if c.URL == "" {
		return nil, invalid("EMQX adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("EMQX adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.SecretKey = strings.TrimSpace(c.SecretKey)
	if c.APIKey == "" || c.SecretKey == "" {
		return nil, invalid("EMQX API anahtarı ve gizli anahtarı gerekli")
	}
	if len(c.APIKey) > 256 || strings.ContainsAny(c.APIKey, "\r\n: ") || len(c.SecretKey) > 1024 || strings.ContainsAny(c.SecretKey, "\r\n") {
		return nil, invalid("EMQX API anahtarı ya da gizli anahtarı geçersiz")
	}
	if c.MaxStopped < 0 || c.MaxStopped > 1000 {
		return nil, invalid("EMQX çalışmayan düğüm sınırı 0-1000 olmalı")
	}
	if c.MaxConnections < 0 || c.MaxConnections > 1_000_000_000 {
		return nil, invalid("EMQX bağlantı kapasitesi geçersiz")
	}
	if c.MaxConnPct == -1 {
		c.MaxConnPct = 90
	}
	if c.MaxConnPct < 0 || c.MaxConnPct > 100 {
		return nil, invalid("EMQX bağlantı yüzdesi sınırı 0-100 olmalı")
	}
	return encode(c), nil
}

func (emqxChecker) Target(raw json.RawMessage) string {
	var c EMQXConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type emqxNode struct {
	Node            string `json:"node"`
	Status          string `json:"node_status"`
	Version         string `json:"version"`
	Connections     *int64 `json:"connections"`
	LiveConnections *int64 `json:"live_connections"`
}

// emqxEval /api/v5/nodes yanıtını değerlendirir (saf).
func emqxEval(c EMQXConfig, code int, ctype string, body []byte) (bool, string) {
	switch {
	case code == http.StatusUnauthorized:
		return false, "EMQX API anahtarını reddetti (HTTP 401): anahtarı ve gizli anahtarı denetleyin"
	case code == http.StatusForbidden:
		return false, "EMQX isteği reddetti (HTTP 403): API anahtarının rolü düğümleri okumaya izin vermiyor"
	case code == http.StatusNotFound:
		return false, "EMQX API ucu bulunamadı (HTTP 404): adres EMQX 5 panosu (18083) değil olabilir"
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("EMQX yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code != http.StatusOK:
		return false, fmt.Sprintf("EMQX yanıtı HTTP %d", code)
	}
	var nodes []emqxNode
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &nodes) != nil {
		return false, "EMQX yanıtı okunamadı: adres EMQX değil olabilir"
	}
	if len(nodes) == 0 {
		return false, "EMQX düğüm listesi boş"
	}
	var stopped []string
	var conns int64
	version := ""
	for _, n := range nodes {
		if !strings.EqualFold(strings.TrimSpace(n.Status), "running") {
			stopped = append(stopped, truncate(strings.TrimSpace(n.Node), 60))
			continue
		}
		switch {
		case n.LiveConnections != nil:
			conns += *n.LiveConnections
		case n.Connections != nil:
			conns += *n.Connections
		}
		if version == "" {
			version = truncate(strings.TrimSpace(n.Version), 40)
		}
	}
	if len(stopped) > c.MaxStopped {
		list := strings.Join(stopped, ", ")
		if len(stopped) > 5 {
			list = strings.Join(stopped[:5], ", ") + ", ..."
		}
		return false, fmt.Sprintf("EMQX'te %d/%d düğüm çalışmıyor (sınır %d): %s", len(stopped), len(nodes), c.MaxStopped, list)
	}
	running := len(nodes) - len(stopped)
	var parts []string
	if c.MaxConnections > 0 {
		pct := int(conns * 100 / int64(c.MaxConnections))
		if c.MaxConnPct > 0 && pct > c.MaxConnPct {
			return false, fmt.Sprintf("EMQX bağlantıları %d/%d, kapasitenin %%%d kadarı (sınır %%%d)", conns, c.MaxConnections, pct, c.MaxConnPct)
		}
		parts = append(parts, fmt.Sprintf("EMQX çalışıyor: %d/%d düğüm, %d/%d bağlantı (%%%d)", running, len(nodes), conns, c.MaxConnections, pct))
	} else {
		parts = append(parts, fmt.Sprintf("EMQX çalışıyor: %d/%d düğüm, %d bağlantı", running, len(nodes), conns))
	}
	if version != "" {
		parts = append(parts, fmt.Sprintf("EMQX sürümü %s", version))
	}
	if len(stopped) > 0 {
		parts = append(parts, fmt.Sprintf("Çalışmayan düğümler sınır içinde: %s", strings.Join(stopped, ", ")))
	}
	return true, strings.Join(parts, "; ")
}

func (emqxChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EMQXConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v5/nodes", nil)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	req.SetBasicAuth(c.APIKey, c.SecretKey)
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ok, msg := emqxEval(c, resp.StatusCode, resp.Header.Get("Content-Type"), body)
	return Result{Up: ok, PingMs: ping, Message: msg}
}
