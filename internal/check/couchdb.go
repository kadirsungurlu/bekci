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

// CouchDB izleyicisi: GET /_up {"status":"ok"} dönmezse (bakım kipi, 404 vb.)
// çalışmıyor sayılır. Küme denetimi açıksa GET /_membership okunur:
// cluster_nodes (yapılandırılmış üyeler) içinde olup all_nodes (bu düğümün
// bağlı olduğu düğümler) içinde olmayan düğümler eksiktir; sayıları
// max_missing sınırını aşarsa çalışmıyor sayılır. /_membership sunucu
// yöneticisi ister: Basic kimlik (parola sır).

type CouchDBConfig struct {
	URL        string `json:"url"` // ör. http://couch.example.com:5984
	Username   string `json:"username,omitempty"`
	Password   string `json:"password,omitempty"`
	Membership bool   `json:"membership,omitempty"`
	MaxMissing int    `json:"max_missing"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type couchdbChecker struct{}

func init() { Register("couchdb", couchdbChecker{}) }

func (couchdbChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CouchDBConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan Fauxton adresi (/_utils/#/_all_dbs) kabul edilir.
	c.URL, _, _ = strings.Cut(strings.TrimSpace(c.URL), "#")
	c.URL = strings.TrimRight(strings.TrimSuffix(strings.TrimRight(c.URL, "/"), "/_utils"), "/")
	if c.URL == "" {
		return nil, invalid("CouchDB adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("CouchDB adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.User != nil || (u.Path != "" && u.Path != "/") {
		return nil, invalid("CouchDB adresi yalnız şema, ad ve bağlantı noktası olmalı")
	}
	c.URL = u.Scheme + "://" + u.Host
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MaxMissing < 0 || c.MaxMissing > 1000 {
		return nil, invalid("Eksik düğüm sınırı 0-1000 arasında olmalı")
	}
	if !c.Membership {
		c.MaxMissing = 0
	}
	return encode(c), nil
}

func (couchdbChecker) Target(raw json.RawMessage) string {
	var c CouchDBConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type couchMembership struct {
	AllNodes     []string `json:"all_nodes"`
	ClusterNodes []string `json:"cluster_nodes"`
}

func (couchdbChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CouchDBConfig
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
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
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
	code, body, err := get("/_up")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CouchDB kimliği reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code)}
	}
	var up struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(body, &up) != nil || up.Status == "" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt CouchDB /_up ucu gibi görünmüyor (HTTP %d)", code)}
	}
	if up.Status == "maintenance_mode" {
		return Result{Up: false, PingMs: ping, Message: "CouchDB bakım kipinde (maintenance_mode)"}
	}
	if code != http.StatusOK || up.Status != "ok" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CouchDB durumu %s (HTTP %d)", up.Status, code)}
	}
	if !c.Membership {
		return Result{Up: true, PingMs: ping, Message: "CouchDB çalışıyor"}
	}
	code, body, err = get("/_membership")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CouchDB /_membership için sunucu yöneticisi gerekli (HTTP %d)", code)}
	}
	var m couchMembership
	if code != http.StatusOK || json.Unmarshal(body, &m) != nil || m.ClusterNodes == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CouchDB küme üyeliği okunamadı (HTTP %d)", code)}
	}
	return couchdbVerdict(c, m, ping)
}

// couchdbVerdict üyelik yanıtını sınırla karşılaştırır (saf).
func couchdbVerdict(c CouchDBConfig, m couchMembership, ping int64) Result {
	have := map[string]bool{}
	for _, n := range m.AllNodes {
		have[n] = true
	}
	var missing []string
	for _, n := range m.ClusterNodes {
		if !have[n] {
			missing = append(missing, n)
		}
	}
	total := len(m.ClusterNodes)
	if len(missing) == 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("CouchDB çalışıyor; %d/%d küme düğümü bağlı", total, total)}
	}
	sort.Strings(missing)
	n := len(missing)
	list := missing
	more := ""
	if n > 5 {
		more = fmt.Sprintf(" (+%d)", n-5)
		list = missing[:5]
	}
	names := strings.Join(list, ", ") + more
	if n > c.MaxMissing {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("CouchDB: %d/%d küme düğümü bağlı değil (sınır %d): %s", n, total, c.MaxMissing, names)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("CouchDB çalışıyor; %d/%d küme düğümü bağlı değil, sınır içinde: %s", n, total, names)}
}
