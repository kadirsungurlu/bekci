package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Wazuh izleyicisi. Wazuh sunucu API'si (varsayılan :55000) için önce
// POST /security/user/authenticate (Basic) ile JWT alınır, ardından:
//   - GET /manager/status: çekirdek süreçlerden (analysisd, remoted, db,
//     modulesd, execd, monitord, logcollector, syscheckd) "running" olmayan
//     varsa down.
//   - GET /agents?select=name,status: yönetici (000) dışındaki ajanlardan
//     disconnected (ve ignore_never kapalıyken never_connected) olanların
//     sayısı max_disconnected sınırını aşarsa down, ilk 5 ad iletide.
//   - GET /: api_version iletiye eklenir (okunamazsa yok sayılır).
//
// names (virgülle, sonda * önek) ajan adına uyar; uyan ajan yoksa down.
// Yalnız okuma; yönlendirme izlenmez, parola ve belirteç iletiye girmez.

type WazuhConfig struct {
	URL             string `json:"url"`
	Username        string `json:"username"`
	Password        string `json:"password,omitempty"`
	Names           string `json:"names,omitempty"`
	MaxDisconnected int    `json:"max_disconnected"`
	IgnoreNever     bool   `json:"ignore_never,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type wazuhChecker struct{}

func init() { Register("wazuh", wazuhChecker{}) }

func (wazuhChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WazuhConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "app", "security", "manager", "agents")
	if c.URL == "" {
		return nil, invalid("Wazuh API adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Wazuh API adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("Wazuh kullanıcı adı ve parolası gerekli")
	}
	if len(c.Username) > 256 || len(c.Password) > 1024 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Wazuh kullanıcı adı ya da parolası geçersiz")
	}
	parts := argocdList(c.Names)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Wazuh ajan süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	if c.MaxDisconnected < 0 || c.MaxDisconnected > 100000 {
		return nil, invalid("En çok bağlı olmayan ajan 0-100000 olmalı")
	}
	return encode(c), nil
}

func (wazuhChecker) Target(raw json.RawMessage) string {
	var c WazuhConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// wazuhCore: kurulumda hep çalışması beklenen süreçler. Diğerleri
// (agentlessd, integratord, maild, csyslogd, dbd, clusterd) yapılandırmaya
// bağlı olarak durmuş olabilir, sayılmaz. 3.x adları ossec- önekiyle gelir.
var wazuhCore = []string{"analysisd", "remoted", "db", "modulesd", "execd", "monitord", "logcollector", "syscheckd"}

var wazuhDaemonRe = regexp.MustCompile(`(wazuh-[a-z]+)->([a-z_]+)`)

// wazuhHTTPErr giriş dışındaki uçların HTTP hata iletisini verir. Bir çekirdek
// süreç durunca API giriş dahil 500 ve 1017 koduyla süreci adıyla bildirir.
func wazuhHTTPErr(code int, body []byte) string {
	if code >= 500 {
		var e struct {
			Detail string `json:"detail"`
		}
		json.Unmarshal(body, &e)
		var bad []string
		for _, m := range wazuhDaemonRe.FindAllStringSubmatch(e.Detail, 10) {
			bad = append(bad, truncate(m[1], 40)+" ("+truncate(m[2], 20)+")")
		}
		if len(bad) > 0 {
			return fmt.Sprintf("Wazuh yönetici süreci çalışmıyor: %s", strings.Join(bad, ", "))
		}
	}
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Wazuh kullanıcısının yetkisi yok (HTTP %d): agent:read ve manager:read izni verin", code)
	case code == http.StatusNotFound:
		return "Wazuh API ucu bulunamadı (HTTP 404): adresi denetleyin (sunucu API'si varsayılan 55000 portunda)"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Wazuh yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Wazuh yanıtı HTTP %d", code)
}

// wazuhManagerVerdict /manager/status yanıtını değerlendirir (saf).
func wazuhManagerVerdict(body []byte) (bool, string) {
	var resp struct {
		Data *struct {
			Items []map[string]string `json:"affected_items"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Data == nil || len(resp.Data.Items) == 0 {
		return false, "Wazuh yanıtı okunamadı: adres Wazuh API'si değil olabilir"
	}
	st := map[string]string{}
	for _, it := range resp.Data.Items {
		for k, v := range it {
			k = strings.TrimPrefix(strings.TrimPrefix(k, "wazuh-"), "ossec-")
			st[k] = v
		}
	}
	var bad []string
	for _, p := range wazuhCore {
		if v, ok := st[p]; ok && v != "running" {
			bad = append(bad, "wazuh-"+p+" ("+truncate(v, 20)+")")
		}
	}
	if len(bad) > 0 {
		return false, fmt.Sprintf("Wazuh yönetici süreci çalışmıyor: %s", strings.Join(bad, ", "))
	}
	return true, ""
}

type wazuhAgent struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// wazuhAgentsVerdict /agents yanıtını değerlendirir (saf).
func wazuhAgentsVerdict(c WazuhConfig, body []byte) (bool, string) {
	var resp struct {
		Data *struct {
			Items *[]wazuhAgent `json:"affected_items"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &resp) != nil || resp.Data == nil || resp.Data.Items == nil {
		return false, "Wazuh yanıtı okunamadı: adres Wazuh API'si değil olabilir"
	}
	// Yönetici (000) hep listededir; agent:read izni olmayan kullanıcıya API hata
	// değil 200 ile boş liste döner.
	if len(*resp.Data.Items) == 0 {
		return false, "Wazuh hiç ajan göstermedi: kullanıcıya agent:read izni verin"
	}
	var names []string
	if c.Names != "" {
		names = strings.Split(c.Names, ",")
	}
	total, never, pending := 0, 0, 0
	var bad []string
	for _, a := range *resp.Data.Items {
		if a.ID == "000" {
			continue
		}
		if names != nil && !netbirdMatch(names, a.Name) {
			continue
		}
		total++
		switch a.Status {
		case "disconnected":
			bad = append(bad, truncate(a.Name, 60))
		case "never_connected":
			never++
			if !c.IgnoreNever {
				bad = append(bad, truncate(a.Name, 60)+" (never)")
			}
		case "pending":
			pending++
		}
	}
	if total == 0 && names != nil {
		return false, "Wazuh: süzgece uyan ajan yok"
	}
	if len(bad) > c.MaxDisconnected {
		sort.SliceStable(bad, func(i, j int) bool {
			return !strings.HasSuffix(bad[i], " (never)") && strings.HasSuffix(bad[j], " (never)")
		})
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Wazuh: %d/%d ajan bağlı değil: %s", len(bad), total, strings.Join(list, ", "))
	}
	if len(bad) > 0 || never > 0 || pending > 0 {
		return true, fmt.Sprintf("Wazuh çalışıyor: %d ajan, %d bağlı değil, %d hiç bağlanmamış, %d bekliyor", total, len(bad), never, pending)
	}
	return true, fmt.Sprintf("Wazuh çalışıyor: %d ajan", total)
}

func (wazuhChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WazuhConfig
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
	do := func(method, path, token string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if token == "" {
			req.SetBasicAuth(c.Username, c.Password)
		} else {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		return resp.StatusCode, body, nil
	}

	code, body, err := do(http.MethodPost, "/security/user/authenticate", "")
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Wazuh kullanıcı adı ya da parolası reddedildi (HTTP %d)", code))
	case code != http.StatusOK:
		return fail(wazuhHTTPErr(code, body))
	}
	var auth struct {
		Data struct {
			Token string `json:"token"`
		} `json:"data"`
	}
	if json.Unmarshal(body, &auth) != nil || auth.Data.Token == "" {
		return fail("Wazuh yanıtı okunamadı: adres Wazuh API'si değil olabilir")
	}
	tok := auth.Data.Token

	code, body, err = do(http.MethodGet, "/manager/status", tok)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(wazuhHTTPErr(code, body))
	}
	if ok, msg := wazuhManagerVerdict(body); !ok {
		return fail(msg)
	}

	code, body, err = do(http.MethodGet, "/agents?select=name,status&limit=100000", tok)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if code != http.StatusOK {
		return fail(wazuhHTTPErr(code, body))
	}
	up, msg := wazuhAgentsVerdict(c, body)
	if up {
		if code, body, err := do(http.MethodGet, "/", tok); err == nil && code == http.StatusOK {
			var info struct {
				Data struct {
					Version string `json:"api_version"`
				} `json:"data"`
			}
			if json.Unmarshal(body, &info) == nil && info.Data.Version != "" {
				msg += "; " + fmt.Sprintf("Wazuh sürümü %s", truncate(info.Data.Version, 30))
			}
		}
	}
	return Result{Up: up, PingMs: ping, Message: msg}
}
