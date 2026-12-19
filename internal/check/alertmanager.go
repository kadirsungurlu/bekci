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

// Alertmanager izleyicisi: önce GET /-/ready (200 değilse çalışmıyor), sonra
// GET /api/v2/status. cluster.status "ready" değilse (settling: eşlerle
// uzlaşma sürüyor) çalışmıyor sayılır; "disabled" (tek düğüm, --cluster.
// listen-address="") yalnız min_peers verilmişse sorundur. min_peers kümede
// görülen eş sayısı (kendisi dahil) alt sınırıdır: altına düşerse bölünmüş ya
// da eşi kopmuş küme demektir. Adres yol öneki (--web.route-prefix) içerebilir;
// web.config.file ile Basic kimlik isteğe bağlıdır.

type AlertmanagerConfig struct {
	URL       string `json:"url"` // ör. http://am.example.com:9093
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	MinPeers  int    `json:"min_peers"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type alertmanagerChecker struct{}

func init() { Register("alertmanager", alertmanagerChecker{}) }

func (alertmanagerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AlertmanagerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Alertmanager adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Alertmanager adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Alertmanager adresinde sorgu, parça ya da kimlik olmamalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if c.MinPeers < 0 || c.MinPeers > 100 {
		return nil, invalid("En az eş sayısı 0-100 arasında olmalı")
	}
	return encode(c), nil
}

func (alertmanagerChecker) Target(raw json.RawMessage) string {
	var c AlertmanagerConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type alertmanagerStatus struct {
	Cluster *struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Peers  []struct {
			Name    string `json:"name"`
			Address string `json:"address"`
		} `json:"peers"`
	} `json:"cluster"`
	VersionInfo struct {
		Version string `json:"version"`
	} `json:"versionInfo"`
}

func (alertmanagerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AlertmanagerConfig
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
		body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, body, err
	}
	start := time.Now()
	code, _, err := get("/-/ready")
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if code == http.StatusUnauthorized {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Alertmanager kimlik istiyor (HTTP 401): kullanıcı adı ve parolayı denetleyin"}
	}
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Alertmanager /-/ready ucu bulunamadı (HTTP 404): yol önekini (--web.route-prefix) adrese ekleyin"}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Alertmanager hazır değil (HTTP %d)", code)}
	}
	code, body, err := get("/api/v2/status")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	var st alertmanagerStatus
	if code != http.StatusOK || json.Unmarshal(body, &st) != nil || st.Cluster == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Alertmanager /api/v2/status ucu gibi görünmüyor (HTTP %d)", code)}
	}
	return alertmanagerVerdict(c, st, ping)
}

// alertmanagerVerdict küme durumunu ve eş sayısını değerlendirir (saf).
func alertmanagerVerdict(c AlertmanagerConfig, st alertmanagerStatus, ping int64) Result {
	ver := ""
	if v := st.VersionInfo.Version; v != "" {
		ver = " " + v
	}
	cl := st.Cluster
	n := len(cl.Peers)
	switch cl.Status {
	case "disabled":
		if c.MinPeers > 0 {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s kümesi kapalı (tek düğüm), en az %d eş bekleniyordu", ver, c.MinPeers)}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s çalışıyor (küme kapalı, tek düğüm)", ver)}
	case "ready":
	case "settling":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s kümesi henüz uzlaşmadı (settling), %d eş", ver, n)}
	default:
		s := cl.Status
		if s == "" {
			s = "?"
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s küme durumu %s, %d eş", ver, s, n)}
	}
	if c.MinPeers > 0 && n < c.MinPeers {
		names := make([]string, 0, n)
		for _, p := range cl.Peers {
			if p.Address != "" {
				names = append(names, p.Address)
			} else {
				names = append(names, p.Name)
			}
		}
		sort.Strings(names)
		list := ""
		if len(names) > 0 {
			list = ": " + couchbaseNames(names)
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s kümesinde %d eş görülüyor (en az %d)%s", ver, n, c.MinPeers, list)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Alertmanager%s çalışıyor; küme hazır, %d eş", ver, n)}
}
