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

// Patroni izleyicisi: herhangi bir üyenin REST API'sinden (varsayılan 8008)
// GET /cluster okunur. Lider (ya da bekleme kümesinde standby_leader) yoksa
// down; running/streaming dışındaki üyeler sağlıksız sayılır ve sayısı
// max_unhealthy'yi aşarsa down; max_lag_mb doluysa en büyük replika gecikmesi
// (bayt, "unknown" sağlıksız) sınırı aşınca down. Basic kimlik isteğe bağlı.

type PatroniConfig struct {
	URL          string `json:"url"` // ör. http://pg1.example.com:8008
	Username     string `json:"username,omitempty"`
	Password     string `json:"password,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy"`
	MaxLagMB     int    `json:"max_lag_mb"` // 0 = kapalı
	// MinMembers: durdurulan üye TTL dolunca /cluster listesinden tamamen düşer,
	// sağlıksız sayılmaz; beklenen üye sayısı ancak bununla denetlenir (0 = kapalı).
	MinMembers int  `json:"min_members,omitempty"`
	IgnoreTLS  bool `json:"ignore_tls"`
}

type patroniChecker struct{}

func init() { Register("patroni", patroniChecker{}) }

func (patroniChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PatroniConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan uç adresi (/cluster, /patroni, /health ...) köke iner.
	c.URL = panoKoku(c.URL, "cluster", "patroni", "health", "liveness", "readiness", "leader", "primary", "replica", "history", "config", "metrics")
	if c.URL == "" {
		return nil, invalid("Patroni adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Patroni adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("Patroni adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 100 {
		return nil, invalid("Sağlıksız üye sınırı 0-100 arasında olmalı")
	}
	if c.MinMembers < 0 || c.MinMembers > 100 {
		return nil, invalid("En az üye sayısı 0-100 arasında olmalı")
	}
	if c.MaxLagMB < 0 || c.MaxLagMB > 1000000 {
		return nil, invalid("Gecikme sınırı 0-1000000 MB arasında olmalı")
	}
	return encode(c), nil
}

func (patroniChecker) Target(raw json.RawMessage) string {
	var c PatroniConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type patroniMember struct {
	Name  string          `json:"name"`
	Role  string          `json:"role"`
	State string          `json:"state"`
	Lag   json.RawMessage `json:"lag"`
}

type patroniCluster struct {
	Members []patroniMember `json:"members"`
	Scope   string          `json:"scope"`
	Pause   bool            `json:"pause"`
}

func (patroniChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PatroniConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/cluster", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Patroni kimliği reddetti (HTTP %d): kullanıcı adı ya da parola yanlış", resp.StatusCode)}
	}
	if resp.StatusCode == http.StatusServiceUnavailable {
		// Patroni DCS'ye (etcd, Consul, ZooKeeper) ulaşamayınca /cluster 503 döner.
		return Result{Up: false, PingMs: ping, Message: "Patroni küme durumunu okuyamıyor (HTTP 503): DCS (etcd, Consul, ZooKeeper) erişilemiyor olabilir"}
	}
	var cl patroniCluster
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &cl) != nil || cl.Members == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Patroni /cluster ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return patroniVerdict(c, cl, ping)
}

// patroniLag üyenin gecikmesini bayt olarak verir; sayı değilse (ör. "unknown") ok=false.
func patroniLag(r json.RawMessage) (int64, bool) {
	var n float64
	if len(r) == 0 || json.Unmarshal(r, &n) != nil || n < 0 {
		return 0, false
	}
	return int64(n), true
}

func patroniList(names []string) string {
	sort.Strings(names)
	more := ""
	if len(names) > 5 {
		more = fmt.Sprintf(" (+%d)", len(names)-5)
		names = names[:5]
	}
	return strings.Join(names, ", ") + more
}

// patroniVerdict /cluster yanıtını yapılandırmaya göre değerlendirir (saf).
func patroniVerdict(c PatroniConfig, cl patroniCluster, ping int64) Result {
	scope := cl.Scope
	if scope == "" {
		scope = "Patroni"
	}
	paused := ""
	if cl.Pause {
		paused = "; " + "bakım kipi açık"
	}
	leader := ""
	var bad []string
	var worstName string
	var worstLag int64 = -1
	unknownLag := ""
	for _, m := range cl.Members {
		if m.Role == "leader" || m.Role == "standby_leader" || m.Role == "master" {
			if m.State == "running" || m.State == "streaming" {
				leader = m.Name
			}
		}
		if m.State != "running" && m.State != "streaming" {
			st := m.State
			if st == "" {
				st = "?"
			}
			bad = append(bad, m.Name+" "+st)
			continue
		}
		if m.Role == "leader" || m.Role == "standby_leader" || m.Role == "master" {
			continue
		}
		if lag, ok := patroniLag(m.Lag); ok {
			if lag > worstLag {
				worstLag, worstName = lag, m.Name
			}
		} else if len(m.Lag) > 0 && unknownLag == "" {
			unknownLag = m.Name
		}
	}
	if leader == "" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s kümesinde çalışan lider yok", scope) + paused}
	}
	if len(bad) > c.MaxUnhealthy {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %d sağlıksız üye (sınır %d): %s", scope, len(bad), c.MaxUnhealthy, patroniList(bad))}
	}
	if healthy := len(cl.Members) - len(bad); c.MinMembers > 0 && healthy < c.MinMembers {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %d sağlıklı üye, en az %d bekleniyor (durdurulan üye listeden düşer)", scope, healthy, c.MinMembers) + paused}
	}
	if c.MaxLagMB > 0 {
		if unknownLag != "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %s replikasının gecikmesi bilinmiyor", scope, unknownLag)}
		}
		if worstLag > int64(c.MaxLagMB)<<20 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %s replikası %.1f MB geride (sınır %d MB)", scope, worstName, float64(worstLag)/(1<<20), c.MaxLagMB)}
		}
	}
	msg := fmt.Sprintf("%s lider %s, %d üye", scope, leader, len(cl.Members))
	if worstLag >= 0 {
		msg += "; " + fmt.Sprintf("en büyük gecikme %.1f MB", float64(worstLag)/(1<<20))
	}
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sağlıksız üye: %s", patroniList(bad))
	}
	return Result{Up: true, PingMs: ping, Message: msg + paused}
}
