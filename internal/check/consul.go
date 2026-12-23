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

// Consul izleyicisi: önce GET /v1/status/leader (boş dize = kümede lider yok,
// Raft çoğunluğu kaybolmuş), sonra GET /v1/health/state/critical ile kritik
// durumdaki sağlık denetimlerini sayar. Servis süzgeci verilirse yalnız o
// servislerin denetimleri sayılır. ACL açık kümelerde X-Consul-Token gönderilir
// (node:read + service:read yeterli).

type ConsulConfig struct {
	URL         string `json:"url"` // ör. http://consul.example.com:8500
	Token       string `json:"token,omitempty"`
	Services    string `json:"services,omitempty"` // virgülle ayrılmış servis adları
	MaxCritical int    `json:"max_critical"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type consulChecker struct{}

func init() { Register("consul", consulChecker{}) }

func (consulChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ConsulConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Consul adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Consul adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Consul adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Token = strings.TrimSpace(c.Token)
	if strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("ACL belirteci geçersiz")
	}
	var svcs []string
	for _, s := range strings.Split(c.Services, ",") {
		if s = strings.TrimSpace(s); s != "" {
			svcs = append(svcs, s)
		}
	}
	if len(svcs) > 50 {
		return nil, invalid("En çok 50 servis adı girilebilir")
	}
	c.Services = strings.Join(svcs, ",")
	if c.MaxCritical < 0 || c.MaxCritical > 100000 {
		return nil, invalid("Kritik denetim sınırı 0-100000 arasında olmalı")
	}
	return encode(c), nil
}

func (consulChecker) Target(raw json.RawMessage) string {
	var c ConsulConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type consulHealthCheck struct {
	Node        string `json:"Node"`
	CheckID     string `json:"CheckID"`
	Name        string `json:"Name"`
	ServiceName string `json:"ServiceName"`
}

func (consulChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ConsulConfig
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
			req.Header.Set("X-Consul-Token", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, body, err := get("/v1/status/leader")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Consul belirteci reddetti (HTTP %d): ACL belirteci gerekli ya da yetkisiz", code)}
	}
	var leader string
	if code != http.StatusOK || json.Unmarshal(body, &leader) != nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Consul API'si gibi görünmüyor (HTTP %d)", code)}
	}
	if leader == "" {
		return Result{Up: false, PingMs: ping, Message: "Consul kümesinde lider yok (Raft çoğunluğu kaybolmuş olabilir)"}
	}
	code, body, err = get("/v1/health/state/critical")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusForbidden || code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Consul belirteci reddetti (HTTP %d): ACL belirteci gerekli ya da yetkisiz", code)}
	}
	var checks []consulHealthCheck
	if code != http.StatusOK || json.Unmarshal(body, &checks) != nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Consul sağlık yanıtı okunamadı (HTTP %d)", code)}
	}
	if msg := consulVisibility(c, get); msg != "" {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	return consulVerdict(c, leader, checks, ping)
}

// consulVisibility ACL süzmesini yakalar: varsayılan politika deny iken
// belirteçsiz ya da yetkisi dar belirteçle Consul 403 vermez, görünmeyen
// kayıtları listeden sessizce çıkarır (Consul 2.1.1'de ölçüldü). Lideri olan
// kümede en az bir düğüm vardır; düğüm listesi boşsa belirteç göremiyordur.
// Servis süzgecindeki ad katalogda görünmüyorsa (yanlış ad ya da service:read
// yok) kritik denetimi de görünmez; hiç servis görünmüyorsa (sunucularda
// "consul" servisi hep vardır) service:read yoktur. Uç okunamazsa karar verilmez.
func consulVisibility(c ConsulConfig, get func(string) (int, []byte, error)) string {
	code, body, err := get("/v1/catalog/nodes")
	var nodes []json.RawMessage
	if err == nil && code == http.StatusOK && json.Unmarshal(body, &nodes) == nil && body != nil && len(nodes) == 0 {
		return "Consul düğüm listesi boş: ACL açık, belirteç yok ya da node:read yetkisi eksik; kritik denetimler görünmez"
	}
	code, body, err = get("/v1/catalog/services")
	var svcs map[string]json.RawMessage
	if err != nil || code != http.StatusOK || json.Unmarshal(body, &svcs) != nil || svcs == nil {
		return ""
	}
	if len(svcs) == 0 { // sunucularda "consul" servisi hep vardır
		return "Consul servis listesi boş: ACL açık, belirteçte service:read yetkisi yok; servis denetimleri görünmez"
	}
	var missing []string
	for _, s := range strings.Split(c.Services, ",") {
		if s != "" && svcs[s] == nil {
			missing = append(missing, s)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return fmt.Sprintf("Consul servisi görünmüyor: %s (ad yanlış ya da belirteçte service:read yetkisi yok)", strings.Join(missing, ", "))
}

// consulVerdict lider ve kritik denetim listesini yapılandırmaya göre değerlendirir (saf).
func consulVerdict(c ConsulConfig, leader string, checks []consulHealthCheck, ping int64) Result {
	want := map[string]bool{}
	for _, s := range strings.Split(c.Services, ",") {
		if s != "" {
			want[s] = true
		}
	}
	var names []string
	seen := map[string]bool{}
	n := 0
	for _, h := range checks {
		if len(want) > 0 && !want[h.ServiceName] {
			continue
		}
		n++
		label := h.ServiceName
		if label == "" {
			label = h.Name
			if label == "" {
				label = h.CheckID
			}
		}
		if h.Node != "" {
			label += "@" + h.Node
		}
		if !seen[label] {
			seen[label] = true
			names = append(names, label)
		}
	}
	if n == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Consul lider %s; kritik denetim yok", leader)}
	}
	sort.Strings(names)
	more := ""
	if len(names) > 5 {
		more = fmt.Sprintf(" (+%d)", len(names)-5)
		names = names[:5]
	}
	list := strings.Join(names, ", ") + more
	if n > c.MaxCritical {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Consul: %d kritik denetim (sınır %d): %s", n, c.MaxCritical, list)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Consul lider %s; %d kritik denetim, sınır içinde: %s", leader, n, list)}
}
