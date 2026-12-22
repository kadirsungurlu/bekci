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

// Buildkite ajanları izleyicisi. GET {api}/v2/organizations/{org}/agents
// (Bearer, read_agents kapsamı) sayfa sayfa okunur. Buildkite listesi yalnız
// bağlı (ya da durmakta olan) ajanları döndürür; bağlantısı kopan ajan
// listeden düşer. Bu yüzden ad süzgecindeki bir ajan listede yoksa ya da
// connection_state "connected" değilse çalışmıyor sayılır. meta süzgeci
// (queue=deploy gibi anahtar=değer, virgülle) yalnız tüm çiftleri taşıyan
// ajanları değerlendirir. min_online > 0 ise en az o kadar bağlı ajan
// gerekir; yoksa en az bir bağlı ajan olmalı ve hiçbiri kopuk olmamalı.
// Yalnız okunur; yönlendirme izlenmez.

type BuildkiteAgentsConfig struct {
	APIURL    string `json:"api_url"`
	Org       string `json:"org"`
	Token     string `json:"token"`
	Agents    string `json:"agents"`
	Meta      string `json:"meta"`
	MinOnline int    `json:"min_online"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

const buildkiteAPIDefault = "https://api.buildkite.com"

type buildkiteAgentsChecker struct{}

func init() { Register("buildkite_agents", buildkiteAgentsChecker{}) }

func buildkiteSlugOK(s string) bool {
	if s == "" || len(s) > 100 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_') {
			return false
		}
	}
	return true
}

func (buildkiteAgentsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c BuildkiteAgentsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.APIURL = strings.TrimRight(strings.TrimSpace(c.APIURL), "/")
	if c.APIURL == "" {
		c.APIURL = buildkiteAPIDefault
	}
	u, err := url.Parse(c.APIURL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Buildkite API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Org = strings.TrimSpace(c.Org)
	if !buildkiteSlugOK(c.Org) {
		return nil, invalid("Buildkite kuruluş kısa adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Buildkite API belirteci gerekli")
	}
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Buildkite API belirteci geçersiz")
	}
	names := splitList(c.Agents)
	if len(names) > 50 || len(strings.Join(names, ",")) > 1000 {
		return nil, invalid("Buildkite ajan süzgeci çok uzun")
	}
	c.Agents = strings.Join(names, ",")
	meta := splitList(c.Meta)
	if len(meta) > 20 || len(strings.Join(meta, ",")) > 500 {
		return nil, invalid("Buildkite meta süzgeci çok uzun")
	}
	for i, m := range meta {
		k, v, ok := strings.Cut(m, "=")
		k, v = strings.TrimSpace(k), strings.TrimSpace(v)
		if !ok || k == "" {
			return nil, invalid("Buildkite meta süzgeci anahtar=değer biçiminde olmalı")
		}
		meta[i] = k + "=" + v
	}
	c.Meta = strings.Join(meta, ",")
	if c.MinOnline < 0 || c.MinOnline > 1000 {
		return nil, invalid("En az çevrimiçi ajan 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (buildkiteAgentsChecker) Target(raw json.RawMessage) string {
	var c BuildkiteAgentsConfig
	json.Unmarshal(raw, &c)
	if c.Meta != "" {
		return c.Org + " / " + c.Meta
	}
	return c.Org
}

type buildkiteAgent struct {
	Name            string          `json:"name"`
	ConnectionState string          `json:"connection_state"`
	MetaData        []string        `json:"meta_data"`
	Job             json.RawMessage `json:"job"`
}

func (a buildkiteAgent) busy() bool {
	j := strings.TrimSpace(string(a.Job))
	return j != "" && j != "null"
}

func (a buildkiteAgent) hasMeta(meta []string) bool {
	for _, m := range meta {
		found := false
		for _, d := range a.MetaData {
			if strings.EqualFold(strings.TrimSpace(d), m) {
				found = true
				break
			}
		}
		if !found {
			return false
		}
	}
	return true
}

// buildkiteAgentsVerdict ajan listesini değerlendirir (saf).
func buildkiteAgentsVerdict(all []buildkiteAgent, names, meta string, minOnline int) (bool, string) {
	var rs []buildkiteAgent
	ms := splitList(meta)
	for _, a := range all {
		if a.hasMeta(ms) {
			rs = append(rs, a)
		}
	}
	online, busy := 0, 0
	var offline []string
	if names != "" {
		by := map[string]buildkiteAgent{}
		for _, a := range rs {
			by[strings.ToLower(a.Name)] = a
		}
		var missing []string
		for _, f := range splitList(names) {
			a, ok := by[strings.ToLower(f)]
			switch {
			case !ok:
				missing = append(missing, f)
			case a.ConnectionState != "connected":
				offline = append(offline, a.Name+" ("+a.ConnectionState+")")
			default:
				online++
				if a.busy() {
					busy++
				}
			}
		}
		if len(missing) > 0 {
			return false, fmt.Sprintf("Buildkite: ajan bağlı değil ya da bulunamadı: %s", ghFirst(missing))
		}
		if len(offline) > 0 {
			return false, fmt.Sprintf("Buildkite: %d ajan bağlı değil: %s", len(offline), ghFirst(offline))
		}
		return true, fmt.Sprintf("Buildkite: %d ajan bağlı (%d meşgul)", online, busy)
	}
	for _, a := range rs {
		if a.ConnectionState == "connected" {
			online++
			if a.busy() {
				busy++
			}
		} else {
			offline = append(offline, a.Name+" ("+a.ConnectionState+")")
		}
	}
	sort.Strings(offline)
	if online == 0 {
		return false, "Buildkite: bağlı ajan yok"
	}
	if minOnline > 0 {
		if online < minOnline {
			return false, fmt.Sprintf("Buildkite: %d ajan bağlı, en az %d olmalı", online, minOnline)
		}
	} else if len(offline) > 0 {
		return false, fmt.Sprintf("Buildkite: %d ajan bağlı değil: %s", len(offline), ghFirst(offline))
	}
	return true, fmt.Sprintf("Buildkite: %d ajan bağlı (%d meşgul)", online, busy)
}

func buildkiteStatus(code int, loc string, body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	json.Unmarshal(body, &e)
	switch {
	case code == http.StatusUnauthorized:
		return "Buildkite API belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden || code == http.StatusTooManyRequests:
		if e.Message != "" {
			return fmt.Sprintf("Buildkite erişimi reddetti (HTTP %d): %s", code, truncate(e.Message, 150))
		}
		return fmt.Sprintf("Buildkite erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Buildkite: kuruluş bulunamadı ya da belirtecin bu kuruluşa erişimi yok"
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("Buildkite API yönlendirdi (HTTP %d -> %s): adresi denetleyin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("Buildkite API yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Buildkite API yanıtı HTTP %d", code)
}

func (buildkiteAgentsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c BuildkiteAgentsConfig
	json.Unmarshal(raw, &c)
	if c.APIURL == "" {
		c.APIURL = buildkiteAPIDefault
	}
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
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	path := "/v2/organizations/" + url.PathEscape(c.Org) + "/agents"
	var all []buildkiteAgent
	for page := 1; page <= 10; page++ {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, fmt.Sprintf("%s%s?per_page=100&page=%d", c.APIURL, path, page), nil)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		req.Header.Set("Authorization", "Bearer "+c.Token)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return res(false, describeErr(ctx, err))
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return res(false, buildkiteStatus(resp.StatusCode, resp.Header.Get("Location"), b))
		}
		var v []buildkiteAgent
		if json.Unmarshal(b, &v) != nil || v == nil {
			return res(false, "Buildkite API yanıtı okunamadı: adres bir Buildkite API'si değil olabilir")
		}
		all = append(all, v...)
		if len(v) < 100 || !strings.Contains(link, `rel="next"`) {
			break
		}
	}
	up, msg := buildkiteAgentsVerdict(all, c.Agents, c.Meta, c.MinOnline)
	return res(up, msg)
}
