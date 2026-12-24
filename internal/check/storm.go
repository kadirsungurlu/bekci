package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Apache Storm izleyicisi. Storm UI REST adresinde (varsayılan 8080)
// GET /api/v1/cluster/summary okunur: supervisor sayısı min_supervisors
// altına düşerse, boş yuva (slotsFree) min_free_slots altına düşerse down.
// GET /api/v1/nimbus/summary: lider (Leader) Nimbus yoksa down.
// topologies doluysa GET /api/v1/topology/summary: adı geçen topoloji yoksa
// ya da durumu ACTIVE (ya da REBALANCING) değilse down. İsteğe bağlı Basic.

type StormConfig struct {
	URL            string `json:"url"` // ör. http://10.0.0.5:8080
	MinSupervisors int    `json:"min_supervisors,omitempty"`
	MinFreeSlots   int    `json:"min_free_slots,omitempty"`
	Topologies     string `json:"topologies,omitempty"` // virgülle ayrılmış ad
	Username       string `json:"username,omitempty"`
	Password       string `json:"password,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type stormChecker struct{}

func init() { Register("storm", stormChecker{}) }

func (stormChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c StormConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Storm UI adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Storm adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Storm adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MinSupervisors < 0 || c.MinSupervisors > 100000 || c.MinFreeSlots < 0 || c.MinFreeSlots > 1000000 {
		return nil, invalid("Storm sınırları geçersiz")
	}
	tops := bsTubes(c.Topologies)
	if len(tops) > 50 {
		return nil, invalid("En çok 50 topoloji girilebilir")
	}
	for _, p := range tops {
		if len(p) > 200 {
			return nil, invalid("Topoloji adı çok uzun")
		}
	}
	c.Topologies = strings.Join(tops, ",")
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (stormChecker) Target(raw json.RawMessage) string {
	var c StormConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type stormCluster struct {
	Version     string `json:"stormVersion"`
	Supervisors *int   `json:"supervisors"`
	SlotsTotal  int    `json:"slotsTotal"`
	SlotsFree   int    `json:"slotsFree"`
	Topologies  int    `json:"topologies"`
}

type stormNimbus struct {
	Host string `json:"host"`
	// port kullanılmaz: Storm 2.8 Offline kayıtta dizge ("6627") döndürür.
	Status string `json:"status"`
}

type stormTopology struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// stormVerdict özetleri değerlendirir (saf). tops nil ise topoloji denetlenmez.
func stormVerdict(c StormConfig, cl stormCluster, nimbuses []stormNimbus, tops []stormTopology) (bool, string) {
	ver := cl.Version
	var bad []string
	leader := false
	for _, n := range nimbuses {
		if strings.EqualFold(n.Status, "Leader") {
			leader = true
		}
	}
	if !leader {
		bad = append(bad, "lider Nimbus yok")
	}
	if *cl.Supervisors < c.MinSupervisors {
		bad = append(bad, fmt.Sprintf("supervisor %d (en az %d)", *cl.Supervisors, c.MinSupervisors))
	}
	if c.MinFreeSlots > 0 && cl.SlotsFree < c.MinFreeSlots {
		bad = append(bad, fmt.Sprintf("boş yuva %d (en az %d)", cl.SlotsFree, c.MinFreeSlots))
	}
	for _, name := range bsTubes(c.Topologies) {
		var found *stormTopology
		for i := range tops {
			if tops[i].Name == name || tops[i].ID == name {
				found = &tops[i]
				break
			}
		}
		switch {
		case found == nil:
			bad = append(bad, fmt.Sprintf("topoloji %s bulunamadı", name))
		case !strings.EqualFold(found.Status, "ACTIVE") && !strings.EqualFold(found.Status, "REBALANCING"):
			bad = append(bad, fmt.Sprintf("topoloji %s durumu %s", name, found.Status))
		}
	}
	if len(bad) > 0 {
		return false, "Storm " + ver + ": " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("Storm %s: supervisor %d, yuva %d/%d boş, topoloji %d", ver, *cl.Supervisors, cl.SlotsFree, cl.SlotsTotal, cl.Topologies)
}

func (stormChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c StormConfig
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
			if errors.Is(ctx.Err(), context.DeadlineExceeded) {
				// Storm UI, Nimbus kapalıyken Thrift bağlantısını beklerken takılır.
				r := fail("Storm UI zaman aşımına uğradı: UI Nimbus'a ulaşamıyor olabilir")
				return &r
			}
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
			r := fail("Yanıt Storm UI gibi görünmüyor (HTTP 404): adres Storm UI adresi olmalı (varsayılan 8080)")
			return &r
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Storm erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin, Kerberos desteklenmez", code))
			return &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Storm yönlendirdi (HTTP %d): adresi denetleyin", code))
			return &r
		case code != http.StatusOK:
			r := fail(fmt.Sprintf("Storm yanıtı HTTP %d", code))
			return &r
		}
		if json.Unmarshal(body, out) != nil {
			r := fail("Storm yanıtı okunamadı")
			return &r
		}
		return nil
	}
	var cl stormCluster
	if r := get("/api/v1/cluster/summary", &cl); r != nil {
		return *r
	}
	if cl.Supervisors == nil {
		return fail("Storm yanıtı okunamadı")
	}
	var ns struct {
		Nimbuses *[]stormNimbus `json:"nimbuses"`
	}
	if r := get("/api/v1/nimbus/summary", &ns); r != nil {
		return *r
	}
	if ns.Nimbuses == nil {
		return fail("Storm yanıtı okunamadı")
	}
	var tops []stormTopology
	if c.Topologies != "" {
		var ts struct {
			Topologies *[]stormTopology `json:"topologies"`
		}
		if r := get("/api/v1/topology/summary", &ts); r != nil {
			return *r
		}
		if ts.Topologies == nil {
			return fail("Storm yanıtı okunamadı")
		}
		tops = *ts.Topologies
	}
	up, msg := stormVerdict(c, cl, *ns.Nimbuses, tops)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
