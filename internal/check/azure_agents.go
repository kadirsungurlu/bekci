package check

import (
	"context"
	"crypto/tls"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Azure DevOps (Services ya da Server) ajan havuzu izleyicisi.
// Havuz adı verilirse önce GET {url}/_apis/distributedtask/pools?poolName=
// ile kimliği bulunur, sonra GET .../pools/{id}/agents?includeAssignedRequest=true
// ile ajanlar okunur. Devre dışı (enabled false) ajanlar sayılmaz. Ad süzgeci
// verilirse her biri var, etkin ve online olmalı; yoksa min_online > 0 ise en az
// o kadar online ajan, değilse tüm etkin ajanlar online olmalı. Kimlik: kişisel
// erişim belirteci (PAT, "Agent Pools: Read"), Basic ":"+PAT. Yalnız okunur;
// yönlendirme izlenmez (geçersiz PAT çoğu zaman oturum açma sayfasına yönlendirir).

type AzureAgentsConfig struct {
	URL       string `json:"url"`
	Pool      string `json:"pool"`
	Token     string `json:"token"`
	Agents    string `json:"agents"`
	MinOnline int    `json:"min_online"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

const azureAPIVersion = "7.1"

type azureAgentsChecker struct{}

func init() { Register("azure_agents", azureAgentsChecker{}) }

func (azureAgentsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AzureAgentsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Azure DevOps kuruluş adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Azure DevOps adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Pool = strings.TrimSpace(c.Pool)
	if c.Pool == "" || len(c.Pool) > 200 || strings.ContainsAny(c.Pool, "\r\n\t") {
		return nil, invalid("Azure DevOps ajan havuzu adı ya da kimliği gerekli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if c.Token == "" {
		return nil, invalid("Azure DevOps erişim belirteci gerekli")
	}
	if len(c.Token) > 300 || strings.ContainsAny(c.Token, " \t\r\n") {
		return nil, invalid("Azure DevOps erişim belirteci geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Agents, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("Azure DevOps ajan süzgeci çok uzun")
	}
	c.Agents = strings.Join(parts, ",")
	if c.MinOnline < 0 || c.MinOnline > 1000 {
		return nil, invalid("En az çevrimiçi ajan 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (azureAgentsChecker) Target(raw json.RawMessage) string {
	var c AzureAgentsConfig
	json.Unmarshal(raw, &c)
	org := c.URL
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		org = u.Host + u.Path
		if strings.EqualFold(u.Host, "dev.azure.com") {
			org = strings.TrimPrefix(u.Path, "/")
		}
	}
	return org + " / " + c.Pool
}

type azureAgent struct {
	Name            string           `json:"name"`
	Status          string           `json:"status"`
	Enabled         *bool            `json:"enabled"`
	AssignedRequest *json.RawMessage `json:"assignedRequest"`
}

func (a azureAgent) enabled() bool { return a.Enabled == nil || *a.Enabled }
func (a azureAgent) online() bool  { return strings.EqualFold(a.Status, "online") }
func (a azureAgent) busy() bool {
	return a.AssignedRequest != nil && string(*a.AssignedRequest) != "null"
}

// azureAgentsVerdict ajan listesini değerlendirir (saf).
func azureAgentsVerdict(as []azureAgent, filter string, minOnline int) (bool, string) {
	online, busy := 0, 0
	var offline []string
	count := func(a azureAgent) {
		online++
		if a.busy() {
			busy++
		}
	}
	if filter != "" {
		by := map[string]azureAgent{}
		for _, a := range as {
			by[strings.ToLower(a.Name)] = a
		}
		var missing, disabled []string
		for _, f := range strings.Split(filter, ",") {
			a, ok := by[strings.ToLower(f)]
			switch {
			case !ok:
				missing = append(missing, f)
			case !a.enabled():
				disabled = append(disabled, a.Name)
			case !a.online():
				offline = append(offline, a.Name)
			default:
				count(a)
			}
		}
		if len(offline) > 0 {
			return false, fmt.Sprintf("Azure DevOps: %d ajan çevrimdışı: %s", len(offline), ghFirst(offline))
		}
		if len(disabled) > 0 {
			return false, fmt.Sprintf("Azure DevOps: ajan devre dışı: %s", ghFirst(disabled))
		}
		if len(missing) > 0 {
			return false, fmt.Sprintf("Azure DevOps: ajan bulunamadı: %s", ghFirst(missing))
		}
		return true, fmt.Sprintf("Azure DevOps: %d ajan çevrimiçi (%d meşgul)", online, busy)
	}
	enabled := 0
	for _, a := range as {
		if !a.enabled() {
			continue
		}
		enabled++
		if a.online() {
			count(a)
		} else {
			offline = append(offline, a.Name)
		}
	}
	sort.Strings(offline)
	if enabled == 0 {
		return false, "Azure DevOps: havuzda etkin ajan yok"
	}
	if minOnline > 0 {
		if online < minOnline {
			return false, fmt.Sprintf("Azure DevOps: %d ajan çevrimiçi, en az %d olmalı", online, minOnline)
		}
	} else if len(offline) > 0 {
		return false, fmt.Sprintf("Azure DevOps: %d ajan çevrimdışı: %s", len(offline), ghFirst(offline))
	}
	return true, fmt.Sprintf("Azure DevOps: %d ajan çevrimiçi (%d meşgul)", online, busy)
}

func azureStatus(code int, loc string, body []byte) string {
	var e struct {
		Message string `json:"message"`
	}
	json.Unmarshal(body, &e)
	switch {
	case code == http.StatusUnauthorized || code == http.StatusNonAuthoritativeInfo:
		return fmt.Sprintf("Azure DevOps erişim belirteci reddedildi (HTTP %d)", code)
	case code == http.StatusForbidden || code == http.StatusTooManyRequests:
		if e.Message != "" {
			return fmt.Sprintf("Azure DevOps erişimi reddetti (HTTP %d): %s", code, truncate(e.Message, 150))
		}
		return fmt.Sprintf("Azure DevOps erişimi reddetti (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Azure DevOps: kuruluş ya da ajan havuzu bulunamadı"
	case code >= 300 && code < 400:
		if strings.Contains(strings.ToLower(loc), "signin") || strings.Contains(strings.ToLower(loc), "login") {
			return "Azure DevOps erişim belirteci reddedildi (oturum açma sayfasına yönlendirdi)"
		}
		if loc != "" {
			return fmt.Sprintf("Azure DevOps yönlendirdi (HTTP %d -> %s): adresi denetleyin", code, truncate(loc, 100))
		}
		return fmt.Sprintf("Azure DevOps yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Azure DevOps yanıtı HTTP %d", code)
}

func (azureAgentsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AzureAgentsConfig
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
	res := func(up bool, m string) Result {
		return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: m}
	}
	auth := "Basic " + base64.StdEncoding.EncodeToString([]byte(":"+c.Token))
	get := func(path string, q url.Values, out any) string {
		q.Set("api-version", azureAPIVersion)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path+"?"+q.Encode(), nil)
		if err != nil {
			return describeErr(ctx, err)
		}
		req.Header.Set("Authorization", auth)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return describeErr(ctx, err)
		}
		b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			return azureStatus(resp.StatusCode, resp.Header.Get("Location"), b)
		}
		if json.Unmarshal(b, out) != nil {
			return "Azure DevOps yanıtı okunamadı: adres bir Azure DevOps kuruluşu değil olabilir"
		}
		return ""
	}
	type list[T any] struct {
		Count *int `json:"count"`
		Value []T  `json:"value"`
	}
	poolID, err := strconv.Atoi(c.Pool)
	if err != nil || poolID <= 0 {
		var pools list[struct {
			ID   int    `json:"id"`
			Name string `json:"name"`
		}]
		if m := get("/_apis/distributedtask/pools", url.Values{"poolName": {c.Pool}}, &pools); m != "" {
			return res(false, m)
		}
		if pools.Count == nil {
			return res(false, "Azure DevOps yanıtı okunamadı: adres bir Azure DevOps kuruluşu değil olabilir")
		}
		poolID = 0
		for _, p := range pools.Value {
			if strings.EqualFold(p.Name, c.Pool) {
				poolID = p.ID
				break
			}
		}
		if poolID == 0 {
			return res(false, fmt.Sprintf("Azure DevOps: ajan havuzu bulunamadı: %s", truncate(c.Pool, 100)))
		}
	}
	var agents list[azureAgent]
	if m := get(fmt.Sprintf("/_apis/distributedtask/pools/%d/agents", poolID), url.Values{"includeAssignedRequest": {"true"}}, &agents); m != "" {
		return res(false, m)
	}
	if agents.Count == nil {
		return res(false, "Azure DevOps yanıtı okunamadı: adres bir Azure DevOps kuruluşu değil olabilir")
	}
	up, msg := azureAgentsVerdict(agents.Value, c.Agents, c.MinOnline)
	return res(up, msg)
}
