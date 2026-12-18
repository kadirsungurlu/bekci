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

// HashiCorp Vault / OpenBao izleyicisi: GET /v1/sys/health (kimliksiz uç).
// Vault durumu HTTP koduyla da bildirir (200 etkin, 429 yedek, 472 DR ikincil,
// 473 başarım yedeği, 501 başlatılmamış, 503 mühürlü); gövde her durumda aynı
// JSON'dur, karar gövdeden verilir:
//   - başlatılmamış ya da mühürlü her zaman çalışmıyor,
//   - require_active seçiliyse yedek (standby, başarım yedeği, DR ikincil) da çalışmıyor.

type VaultConfig struct {
	URL           string `json:"url"` // ör. https://vault.example.com:8200
	RequireActive bool   `json:"require_active"`
	IgnoreTLS     bool   `json:"ignore_tls"`
}

type vaultChecker struct{}

func init() { Register("vault", vaultChecker{}) }

func (vaultChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VaultConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Vault adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Vault adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Vault adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	return encode(c), nil
}

func (vaultChecker) Target(raw json.RawMessage) string {
	var c VaultConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type vaultHealth struct {
	Initialized   *bool  `json:"initialized"`
	Sealed        bool   `json:"sealed"`
	Standby       bool   `json:"standby"`
	PerfStandby   bool   `json:"performance_standby"`
	DRMode        string `json:"replication_dr_mode"`
	Version       string `json:"version"`
	ClusterName   string `json:"cluster_name"`
	ServerTimeUTC int64  `json:"server_time_utc"`
}

func (vaultChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VaultConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/v1/sys/health", nil)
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
	body, err := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var h vaultHealth
	if json.Unmarshal(body, &h) != nil || h.Initialized == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Vault sağlık ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return vaultVerdict(c, h, ping)
}

// vaultVerdict sağlık yanıtını yapılandırmaya göre değerlendirir (saf).
func vaultVerdict(c VaultConfig, h vaultHealth, ping int64) Result {
	name := h.ClusterName
	if name == "" {
		name = "Vault"
	}
	ver := h.Version
	if ver == "" {
		ver = "?"
	}
	if h.Initialized != nil && !*h.Initialized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s başlatılmamış (vault operator init yapılmamış)", name, ver)}
	}
	if h.Sealed {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s %s mühürlü (sealed): açılana kadar istek karşılamaz", name, ver)}
	}
	var standby, active string
	switch {
	case strings.Contains(h.DRMode, "secondary"):
		standby, active = "%s %s DR ikincil, etkin düğüm bekleniyordu", "%s %s açık, DR ikincil"
	case h.PerfStandby:
		standby, active = "%s %s başarım yedeği, etkin düğüm bekleniyordu", "%s %s açık, başarım yedeği"
	case h.Standby:
		standby, active = "%s %s yedek, etkin düğüm bekleniyordu", "%s %s açık, yedek"
	default:
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s %s açık, etkin", name, ver)}
	}
	if c.RequireActive {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf(standby, name, ver)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf(active, name, ver)}
}
