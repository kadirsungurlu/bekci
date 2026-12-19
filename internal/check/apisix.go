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

// Apache APISIX izleyicisi; control API (varsayılan 127.0.0.1:9090,
// kimliksiz). GET /v1/healthcheck etkin sağlık denetimi açık her upstream
// (ya da route/service içindeki upstream) için düğüm durumlarını döner.
// unhealthy ve mostly_unhealthy düğümler sayılır; toplam max_unhealthy
// sınırını aşarsa down. upstreams süzgeci verilirse yalnız o adlar
// (ör. 1 ya da /apisix/upstreams/1) değerlendirilir, bulunmayan ad down.

type APISIXConfig struct {
	URL          string `json:"url"` // ör. http://127.0.0.1:9090
	Upstreams    string `json:"upstreams,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type apisixChecker struct{}

func init() { Register("apisix", apisixChecker{}) }

func (apisixChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c APISIXConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("APISIX control API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("APISIX control API adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("APISIX control API adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 10000 {
		return nil, invalid("Sağlıksız düğüm sınırı 0-10000 arasında olmalı")
	}
	ups := bsTubes(c.Upstreams)
	if len(ups) > 50 {
		return nil, invalid("En çok 50 upstream yazılabilir")
	}
	c.Upstreams = strings.Join(ups, ",")
	return encode(c), nil
}

func (apisixChecker) Target(raw json.RawMessage) string {
	var c APISIXConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type apisixNode struct {
	IP     string `json:"ip"`
	Host   string `json:"host"`
	Port   int    `json:"port"`
	Status string `json:"status"`
}

// apisixEntry /v1/healthcheck dizisinin bir öğesi. 2.x sürümlerinde
// düğümde status yoktur, sağlıklılar healthy_nodes içindedir.
type apisixEntry struct {
	Name         string       `json:"name"`
	Type         string       `json:"type"`
	Nodes        []apisixNode `json:"nodes"`
	HealthyNodes []apisixNode `json:"healthy_nodes"`
}

func apisixNodeKey(n apisixNode) string {
	h := n.IP
	if h == "" {
		h = n.Host
	}
	return fmt.Sprintf("%s:%d", h, n.Port)
}

// apisixMatch süzgeç adını kayıt adıyla eşler: tam ad ya da son parça.
// /apisix öneki etcd kipinde vardır, yaml (tek başına) kipinde yoktur.
func apisixMatch(name, f string) bool {
	norm := func(s string) string {
		s = strings.TrimPrefix(s, "/")
		return strings.TrimPrefix(s, "apisix/")
	}
	if name == f || norm(f) == norm(name) {
		return true
	}
	i := strings.LastIndex(name, "/")
	return i >= 0 && name[i+1:] == f
}

// apisixVerdict sağlık denetimi listesini değerlendirir (saf).
func apisixVerdict(c APISIXConfig, list []apisixEntry, ping int64) Result {
	filters := bsTubes(c.Upstreams)
	var sel []apisixEntry
	var bad []string
	for _, f := range filters {
		found := false
		for _, e := range list {
			if apisixMatch(e.Name, f) {
				found = true
			}
		}
		if !found {
			bad = append(bad, fmt.Sprintf("%s: sağlık denetimi kaydı yok", f))
		}
	}
	for _, e := range list {
		if len(filters) > 0 {
			ok := false
			for _, f := range filters {
				if apisixMatch(e.Name, f) {
					ok = true
				}
			}
			if !ok {
				continue
			}
		}
		sel = append(sel, e)
	}
	sort.Slice(sel, func(i, j int) bool { return sel[i].Name < sel[j].Name })
	total, sick := 0, 0
	var sickList []string
	for _, e := range sel {
		healthy := map[string]bool{}
		for _, n := range e.HealthyNodes {
			healthy[apisixNodeKey(n)] = true
		}
		for _, n := range e.Nodes {
			total++
			st := strings.ToLower(n.Status)
			isSick := st == "unhealthy" || st == "mostly_unhealthy"
			if st == "" && e.HealthyNodes != nil {
				isSick = !healthy[apisixNodeKey(n)]
			}
			if isSick {
				sick++
				if len(sickList) < 5 {
					sickList = append(sickList, e.Name+" "+apisixNodeKey(n))
				}
			}
		}
	}
	if len(list) == 0 && len(filters) == 0 {
		return Result{Up: true, PingMs: ping, Message: "APISIX ayakta: etkin sağlık denetimi olan upstream yok"}
	}
	detail := fmt.Sprintf("upstream %d, düğüm %d, sağlıksız %d", len(sel), total, sick)
	if sick > c.MaxUnhealthy {
		msg := fmt.Sprintf("sağlıksız düğüm %d (en çok %d): %s", sick, c.MaxUnhealthy, strings.Join(sickList, ", "))
		if sick > len(sickList) {
			msg += fmt.Sprintf(" ve %d tane daha", sick-len(sickList))
		}
		bad = append(bad, msg)
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "APISIX: " + strings.Join(append(bad, detail), "; ")}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("APISIX sağlıklı: %s", detail)}
}

func (apisixChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c APISIXConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/v1/healthcheck", nil)
	if err != nil {
		return down(err.Error())
	}
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: describeErr(ctx, err)}
	}
	if resp.StatusCode == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: "Yanıt APISIX control API'si gibi görünmüyor (HTTP 404): adres control API adresi olmalı (varsayılan 127.0.0.1:9090, apisix.enable_control)"}
	}
	if resp.StatusCode != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("APISIX control API yanıt vermedi (HTTP %d)", resp.StatusCode)}
	}
	trim := strings.TrimSpace(string(body))
	var list []apisixEntry
	// Boş liste bazı sürümlerde {} olarak gelir.
	if trim != "{}" {
		if err := json.Unmarshal(body, &list); err != nil {
			return Result{Up: false, PingMs: ping, Message: "APISIX sağlık denetimi yanıtı okunamadı"}
		}
	}
	return apisixVerdict(c, list, ping)
}
