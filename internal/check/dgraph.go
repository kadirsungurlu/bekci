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

// Dgraph izleyicisi. Alpha HTTP adresinde (varsayılan 8080)
// GET /health?all okunur: kümedeki her örnek (alpha ve zero) listelenir;
// status "healthy" olmayan örnek sayısı max_unhealthy değerini aşarsa,
// sağlıklı alpha sayısı min_alphas altına düşerse down. 503 = hazır değil.
// zero_url verilirse Zero HTTP adresinde (varsayılan 6080) GET /state:
// lideri olmayan grup, ölü (amDead) üye ya da lider Zero yoksa down.
// İsteğe bağlı token X-Dgraph-AuthToken başlığıyla gönderilir.

type DgraphConfig struct {
	URL          string `json:"url"`                // alpha, ör. http://10.0.0.5:8080
	ZeroURL      string `json:"zero_url,omitempty"` // ör. http://10.0.0.5:6080
	MinAlphas    int    `json:"min_alphas,omitempty"`
	MaxUnhealthy int    `json:"max_unhealthy,omitempty"`
	Token        string `json:"token,omitempty"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type dgraphChecker struct{}

func init() { Register("dgraph", dgraphChecker{}) }

func dgraphURL(s string) (string, bool) {
	s = panoAdresi(s, "/health", "/state", "/graphql", "/admin", "/alter", "/query")
	u, err := url.Parse(s)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return s, false
	}
	return s, true
}

func (dgraphChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DgraphConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Dgraph alpha adresi gerekli")
	}
	var ok bool
	if c.URL, ok = dgraphURL(c.URL); !ok {
		return nil, invalid("Dgraph adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.TrimSpace(c.ZeroURL) != "" {
		if c.ZeroURL, ok = dgraphURL(c.ZeroURL); !ok {
			return nil, invalid("Dgraph adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
		}
	} else {
		c.ZeroURL = ""
	}
	if c.MinAlphas < 0 || c.MinAlphas > 10000 || c.MaxUnhealthy < 0 || c.MaxUnhealthy > 10000 {
		return nil, invalid("Dgraph sınırları geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Dgraph belirteci geçersiz")
	}
	return encode(c), nil
}

func (dgraphChecker) Target(raw json.RawMessage) string {
	var c DgraphConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type dgraphInstance struct {
	Instance string `json:"instance"`
	Address  string `json:"address"`
	Status   string `json:"status"`
	Group    string `json:"group"`
	Version  string `json:"version"`
}

type dgraphMember struct {
	Addr   string `json:"addr"`
	Leader bool   `json:"leader"`
	AmDead bool   `json:"amDead"`
}

type dgraphState struct {
	Groups map[string]struct {
		Members map[string]dgraphMember `json:"members"`
	} `json:"groups"`
	Zeros map[string]dgraphMember `json:"zeros"`
}

// dgraphVerdict örnek listesini ve (varsa) Zero durumunu değerlendirir (saf).
func dgraphVerdict(c DgraphConfig, inst []dgraphInstance, st *dgraphState) (bool, string) {
	ver := ""
	alphas, zeros := 0, 0
	var unhealthy []string
	for _, in := range inst {
		if ver == "" && in.Version != "" {
			ver = in.Version
		}
		if !strings.EqualFold(in.Status, "healthy") {
			unhealthy = append(unhealthy, in.Instance+" "+in.Address)
			continue
		}
		switch strings.ToLower(in.Instance) {
		case "alpha":
			alphas++
		case "zero":
			zeros++
		}
	}
	var bad []string
	if len(unhealthy) > c.MaxUnhealthy {
		list := unhealthy
		if len(list) > 5 {
			list = list[:5]
		}
		bad = append(bad, fmt.Sprintf("sağlıksız örnek %d (en çok %d): %s", len(unhealthy), c.MaxUnhealthy, strings.Join(list, ", ")))
	}
	if alphas < c.MinAlphas {
		bad = append(bad, fmt.Sprintf("sağlıklı alpha %d (en az %d)", alphas, c.MinAlphas))
	}
	groups := 0
	if st != nil {
		ids := make([]string, 0, len(st.Groups))
		for id := range st.Groups {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			g := st.Groups[id]
			if len(g.Members) == 0 {
				continue
			}
			groups++
			leader, dead := false, 0
			for _, m := range g.Members {
				if m.Leader {
					leader = true
				}
				if m.AmDead {
					dead++
				}
			}
			if !leader {
				bad = append(bad, fmt.Sprintf("grup %s lidersiz", id))
			}
			if dead > 0 {
				bad = append(bad, fmt.Sprintf("grup %s ölü üye %d", id, dead))
			}
		}
		zl := false
		for _, z := range st.Zeros {
			if z.Leader {
				zl = true
			}
		}
		if !zl {
			bad = append(bad, "lider Zero yok")
		}
	}
	if ver == "" {
		ver = "?"
	}
	if len(bad) > 0 {
		return false, "Dgraph " + ver + ": " + strings.Join(bad, "; ")
	}
	if st != nil {
		return true, fmt.Sprintf("Dgraph %s: alpha %d, zero %d sağlıklı, grup %d", ver, alphas, zeros, groups)
	}
	return true, fmt.Sprintf("Dgraph %s: alpha %d, zero %d sağlıklı", ver, alphas, zeros)
}

func (dgraphChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DgraphConfig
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
	get := func(u string, out any) *Result {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			r := down(err.Error())
			return &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("X-Dgraph-AuthToken", c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return &r
		}
		switch code := resp.StatusCode; {
		case code == http.StatusServiceUnavailable:
			r := fail("Dgraph hazır değil (HTTP 503): örnek başlıyor ya da boşaltma (draining) kipinde")
			return &r
		case code == http.StatusNotFound:
			r := fail("Yanıt Dgraph gibi görünmüyor (HTTP 404): alpha adresi 8080, Zero adresi 6080 olmalı")
			return &r
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Dgraph erişimi reddetti (HTTP %d): belirteci (--security token) denetleyin", code))
			return &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Dgraph yönlendirdi (HTTP %d): adresi denetleyin", code))
			return &r
		case code != http.StatusOK:
			r := fail(fmt.Sprintf("Dgraph yanıtı HTTP %d", code))
			return &r
		}
		if json.Unmarshal(body, out) != nil {
			r := fail("Dgraph yanıtı okunamadı")
			return &r
		}
		return nil
	}
	var inst []dgraphInstance
	if r := get(c.URL+"/health?all", &inst); r != nil {
		return *r
	}
	if len(inst) == 0 {
		return fail("Dgraph yanıtı okunamadı")
	}
	var st *dgraphState
	if c.ZeroURL != "" {
		var s dgraphState
		if r := get(c.ZeroURL+"/state", &s); r != nil {
			return *r
		}
		if s.Groups == nil && s.Zeros == nil {
			return fail("Dgraph yanıtı okunamadı")
		}
		st = &s
	}
	up, msg := dgraphVerdict(c, inst, st)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
