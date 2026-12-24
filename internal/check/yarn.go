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

// Hadoop YARN ResourceManager izleyicisi. RM web adresinde (varsayılan 8088)
// GET /ws/v1/cluster/info okunur: state STARTED değilse down; HA kurulumda
// haState STANDBY yalnız allow_standby ile çalışıyor sayılır (yedek RM'de
// metrik ucu etkin RM'ye yönlendirir, okunmaz). Etkin RM'de
// /ws/v1/cluster/metrics: unhealthyNodes > max_unhealthy, lostNodes > max_lost,
// activeNodes < min_active ise down. İsteğe bağlı Basic kimlik.

type YARNConfig struct {
	URL          string `json:"url"` // ör. http://10.0.0.5:8088
	MaxUnhealthy int    `json:"max_unhealthy,omitempty"`
	MaxLost      int    `json:"max_lost,omitempty"`
	MinActive    int    `json:"min_active,omitempty"`
	AllowStandby bool   `json:"allow_standby,omitempty"`
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type yarnChecker struct{}

func init() { Register("yarn", yarnChecker{}) }

func (yarnChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c YARNConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan RM arayüzü adresi (/cluster/apps, /ui2/#/... vb.) köke iner.
	c.URL = panoKoku(c.URL, "cluster", "ui2", "ws", "jmx", "logs", "conf", "stacks")
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("YARN ResourceManager adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("YARN adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("YARN adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100000 || c.MaxLost < 0 || c.MaxLost > 100000 || c.MinActive < 0 || c.MinActive > 100000 {
		return nil, invalid("YARN sınırları geçersiz")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (yarnChecker) Target(raw json.RawMessage) string {
	var c YARNConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type yarnInfo struct {
	ClusterInfo *struct {
		State   string `json:"state"`
		HAState string `json:"haState"`
		Version string `json:"resourceManagerVersion"`
	} `json:"clusterInfo"`
}

type yarnMetrics struct {
	ClusterMetrics *struct {
		Active      int `json:"activeNodes"`
		Lost        int `json:"lostNodes"`
		Unhealthy   int `json:"unhealthyNodes"`
		AppsPending int `json:"appsPending"`
		AppsRunning int `json:"appsRunning"`
	} `json:"clusterMetrics"`
}

// yarnVerdict metrikleri değerlendirir (saf).
func yarnVerdict(c YARNConfig, ver string, m yarnMetrics) (bool, string) {
	cm := m.ClusterMetrics
	var bad []string
	if cm.Unhealthy > c.MaxUnhealthy {
		bad = append(bad, fmt.Sprintf("sağlıksız düğüm %d (en çok %d)", cm.Unhealthy, c.MaxUnhealthy))
	}
	if cm.Lost > c.MaxLost {
		bad = append(bad, fmt.Sprintf("kayıp düğüm %d (en çok %d)", cm.Lost, c.MaxLost))
	}
	// Hiç etkin NodeManager yoksa iş çalışamaz: sınırlardan bağımsız düşer (SAĞLAM-40f).
	if cm.Active == 0 {
		bad = append(bad, "hiç etkin düğüm yok")
	} else if cm.Active < c.MinActive {
		bad = append(bad, fmt.Sprintf("etkin düğüm %d (en az %d)", cm.Active, c.MinActive))
	}
	if len(bad) > 0 {
		return false, "YARN " + ver + ": " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("YARN %s: etkin düğüm %d, sağlıksız %d, kayıp %d, çalışan uygulama %d, bekleyen %d", ver, cm.Active, cm.Unhealthy, cm.Lost, cm.AppsRunning, cm.AppsPending)
}

func (yarnChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c YARNConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound:
			r := fail("Yanıt YARN ResourceManager gibi görünmüyor (HTTP 404): adres RM web adresi olmalı (varsayılan 8088)")
			return &r
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("YARN erişimi reddetti (HTTP %d): Kerberos (SPNEGO) desteklenmez", code))
			return &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("YARN yönlendirdi (HTTP %d): bu ResourceManager etkin değil olabilir, etkin RM adresini girin", code))
			return &r
		case code != http.StatusOK:
			r := fail(fmt.Sprintf("YARN yanıtı HTTP %d", code))
			return &r
		}
		if json.Unmarshal(body, out) != nil {
			r := fail("YARN yanıtı okunamadı")
			return &r
		}
		return nil
	}
	var info yarnInfo
	if r := get("/ws/v1/cluster/info", &info); r != nil {
		return *r
	}
	if info.ClusterInfo == nil || info.ClusterInfo.State == "" {
		return fail("YARN yanıtı okunamadı")
	}
	ci := info.ClusterInfo
	ver := ci.Version
	if i := strings.IndexByte(ver, ' '); i > 0 {
		ver = ver[:i]
	}
	if !strings.EqualFold(ci.State, "STARTED") {
		return fail(fmt.Sprintf("YARN ResourceManager durumu %s (STARTED değil)", ci.State))
	}
	if strings.EqualFold(ci.HAState, "STANDBY") {
		if c.AllowStandby {
			return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("YARN %s: yedek (STANDBY) ResourceManager", ver)}
		}
		return fail(fmt.Sprintf("YARN %s: ResourceManager yedek (STANDBY) durumda", ver))
	}
	if ci.HAState != "" && !strings.EqualFold(ci.HAState, "ACTIVE") {
		return fail(fmt.Sprintf("YARN %s: ResourceManager HA durumu %s", ver, ci.HAState))
	}
	var m yarnMetrics
	if r := get("/ws/v1/cluster/metrics", &m); r != nil {
		return *r
	}
	if m.ClusterMetrics == nil {
		return fail("YARN yanıtı okunamadı")
	}
	up, msg := yarnVerdict(c, ver, m)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
