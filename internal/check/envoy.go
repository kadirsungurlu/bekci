package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Envoy izleyicisi: yönetim arayüzünden (admin, genelde :9901) önce GET
// /ready okunur (LIVE değilse çalışmıyor), sonra GET /clusters?format=json.
// Her uç (host) için health_status bayraklarına bakılır: etkin sağlık
// denetimi ya da aykırı uç (outlier) denetimi başarısız, EDS durumu
// UNHEALTHY/DRAINING/TIMEOUT, etkin denetim zaman aşımı ya da anında
// dışlama ise uç sağlıksız sayılır (DEGRADED sağlıksız değildir). Sağlıksız
// uç sayısı max_unhealthy sınırını aşarsa çalışmıyor sayılır. Küme süzgeci
// verilirse yalnız o kümeler sayılır ve bulunamayan küme de çalışmıyor
// sayılır. Süzgeçteki kümenin hiç ucu yoksa (ör. adı çözülemeyen STRICT_DNS)
// çalışmıyor sayılır; süzgeçsizken uçsuz kümeler yalnız iletide yazılır.
// Yönetim arayüzü kimlik istemez.

type EnvoyConfig struct {
	URL          string `json:"url"`                // ör. http://envoy.example.com:9901
	Clusters     string `json:"clusters,omitempty"` // virgülle ayrılmış küme adları
	MaxUnhealthy int    `json:"max_unhealthy"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type envoyChecker struct{}

func init() { Register("envoy", envoyChecker{}) }

func (envoyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c EnvoyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Envoy yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Envoy yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Envoy yönetim adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Clusters)
	if len(list) > 50 {
		return nil, invalid("En çok 50 küme adı girilebilir")
	}
	for _, n := range list {
		if len(n) > 255 || strings.ContainsAny(n, " \t\r\n\"") {
			return nil, invalid("Küme adı geçersiz")
		}
	}
	c.Clusters = strings.Join(list, ",")
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 10000 {
		return nil, invalid("Sağlıksız uç sınırı 0-10000 arasında olmalı")
	}
	return encode(c), nil
}

func (envoyChecker) Target(raw json.RawMessage) string {
	var c EnvoyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type envoyHealth struct {
	FailedActive    bool   `json:"failed_active_health_check"`
	FailedOutlier   bool   `json:"failed_outlier_check"`
	ActiveTimeout   bool   `json:"active_hc_timeout"`
	ExcludedImmed   bool   `json:"excluded_via_immediate_hc_fail"`
	EDSHealthStatus string `json:"eds_health_status"`
}

type envoyHost struct {
	Address struct {
		Socket *struct {
			Address string `json:"address"`
			Port    int    `json:"port_value"`
		} `json:"socket_address"`
		Pipe *struct {
			Path string `json:"path"`
		} `json:"pipe"`
	} `json:"address"`
	Hostname string      `json:"hostname"`
	Health   envoyHealth `json:"health_status"`
}

type envoyClusters struct {
	Statuses []struct {
		Name  string      `json:"name"`
		Hosts []envoyHost `json:"host_statuses"`
	} `json:"cluster_statuses"`
}

func (h envoyHost) addr() string {
	switch {
	case h.Address.Socket != nil:
		return net.JoinHostPort(h.Address.Socket.Address, strconv.Itoa(h.Address.Socket.Port))
	case h.Address.Pipe != nil:
		return h.Address.Pipe.Path
	}
	return h.Hostname
}

// envoyReason uç sağlıksızsa nedenini döner, sağlıklıysa boş.
func envoyReason(h envoyHealth) string {
	switch {
	case h.FailedActive:
		return "hc"
	case h.FailedOutlier:
		return "outlier"
	case h.ActiveTimeout:
		return "hc timeout"
	case h.ExcludedImmed:
		return "immediate"
	}
	switch strings.ToUpper(h.EDSHealthStatus) {
	case "UNHEALTHY", "DRAINING", "TIMEOUT":
		return "eds " + strings.ToLower(h.EDSHealthStatus)
	}
	return ""
}

func (envoyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c EnvoyConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/ready", 4<<10)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusServiceUnavailable {
		state := strings.TrimSpace(string(body))
		if len(state) > 40 || state == "" {
			state = "?"
		}
		return Result{Up: false, PingMs: ping, Message: "Envoy hazır değil (/ready): " + state}
	}
	code, body, err = get("/clusters?format=json", 16<<20)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var cl envoyClusters
	if code != http.StatusOK || json.Unmarshal(body, &cl) != nil || cl.Statuses == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Envoy /clusters ucu gibi görünmüyor (HTTP %d)", code)}
	}
	return envoyVerdict(c, cl, ping)
}

// envoyVerdict uç durumlarını sınır ve süzgeçle karşılaştırır (saf).
func envoyVerdict(c EnvoyConfig, cl envoyClusters, ping int64) Result {
	filter := caddyList(c.Clusters)
	want := map[string]bool{}
	for _, n := range filter {
		want[n] = true
	}
	seen := map[string]bool{}
	var bad, empty []string
	total, clusters := 0, 0
	for _, s := range cl.Statuses {
		if len(want) > 0 && !want[s.Name] {
			continue
		}
		if seen[s.Name] {
			continue
		}
		seen[s.Name] = true
		clusters++
		if len(s.Hosts) == 0 {
			empty = append(empty, s.Name)
		}
		for _, h := range s.Hosts {
			total++
			if r := envoyReason(h.Health); r != "" {
				bad = append(bad, fmt.Sprintf("%s/%s (%s)", s.Name, h.addr(), r))
			}
		}
	}
	var missing []string
	for _, n := range filter {
		if !seen[n] {
			missing = append(missing, n)
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Envoy kümesi bulunamadı: " + caddyNames(missing)}
	}
	if total == 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Envoy: %d kümede hiç uç yok", clusters)}
	}
	if len(want) > 0 && len(empty) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Envoy kümesinde uç yok: " + caddyNames(empty)}
	}
	tail := ""
	if len(empty) > 0 {
		tail = "; " + "uçsuz küme: " + caddyNames(empty)
	}
	n := len(bad)
	if n == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Envoy: %d küme, %d uç sağlıklı", clusters, total) + tail}
	}
	if n > c.MaxUnhealthy {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Envoy: %d/%d uç sağlıksız (sınır %d): %s", n, total, c.MaxUnhealthy, caddyNames(bad))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Envoy: %d/%d uç sağlıksız, sınır içinde: %s", n, total, caddyNames(bad)) + tail}
}
