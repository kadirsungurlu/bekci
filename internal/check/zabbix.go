package check

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Zabbix izleyicisi (JSON-RPC <adres>/api_jsonrpc.php). Önce kimliksiz
// apiinfo.version okunur: 6.4 ve üstünde API belirteci Authorization: Bearer
// başlığıyla, 5.4-6.2 arasında isteğin auth alanıyla gönderilir (7.2'de auth
// alanı kalktı; 5.4 öncesinde belirteç yok). problem.get önem derecesi
// min_severity (varsayılan 3 Average) ve üstü açık sorunları döndürür;
// onaylı (acknowledged) ya da bakımda bastırılmış (suppressed) sorunlar
// include_handled kapalıyken sayılmaz, iletide ayrıca sayılır. Sayı max_down
// sınırını aşarsa down, ilk 5 sorun adı iletide. Ana makine grubu süzgeci
// (virgülle, sonda * önek) hostgroup.get ile kimliklere çevrilir; hiçbiri
// uymazsa down. Yönlendirme izlenmez; belirteç iletiye yazılmaz.

type ZabbixConfig struct {
	URL            string `json:"url"` // ör. https://zabbix.ornek.com (ya da /zabbix)
	APIToken       string `json:"api_token,omitempty"`
	MinSeverity    *int   `json:"min_severity,omitempty"`
	MaxDown        int    `json:"max_down"`
	IncludeHandled bool   `json:"include_handled"`
	Groups         string `json:"groups,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type zabbixChecker struct{}

func init() { Register("zabbix", zabbixChecker{}) }

// zabbixSeverity Zabbix'in kendi önem adları (ürün terimi, çevrilmez).
var zabbixSeverity = []string{"Not classified", "Information", "Warning", "Average", "High", "Disaster"}

func (c ZabbixConfig) minSev() int {
	if c.MinSeverity == nil {
		return 3
	}
	return *c.MinSeverity
}

func (zabbixChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ZabbixConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/api_jsonrpc.php", "/index.php", "/zabbix.php"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("Zabbix adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Zabbix adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIToken = strings.TrimSpace(c.APIToken)
	if c.APIToken == "" {
		return nil, invalid("Zabbix API belirteci gerekli")
	}
	if strings.ContainsAny(c.APIToken, " \t\r\n\"\\") || len(c.APIToken) > 512 {
		return nil, invalid("Zabbix API belirteci boşluk ya da tırnak içermemeli")
	}
	sev := c.minSev()
	if sev < 0 || sev > 5 {
		return nil, invalid("Zabbix en düşük önem 0-5 olmalı")
	}
	c.MinSeverity = &sev
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Zabbix sorun sınırı 0-100000 olmalı")
	}
	if c.Groups, err = prtgNames(c.Groups, "Zabbix grup adı geçersiz: %s", "Zabbix grup listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (zabbixChecker) Target(raw json.RawMessage) string {
	var c ZabbixConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// zabbixBearer: belirteç başlıkta mı (6.4+) gider? ok=false: sürüm
// okunamadı ya da 5.4 öncesi (belirteç yok).
func zabbixBearer(version string) (bearer, ok bool) {
	v, ok := zabbixVer(version)
	if !ok {
		return false, false
	}
	return v >= 604, v >= 504
}

// zabbixVer "8.0.1" -> 800.
func zabbixVer(version string) (int, bool) {
	p := strings.SplitN(strings.TrimSpace(version), ".", 3)
	if len(p) < 2 {
		return 0, false
	}
	major, e1 := strconv.Atoi(p[0])
	minor, e2 := strconv.Atoi(p[1])
	if e1 != nil || e2 != nil {
		return 0, false
	}
	return major*100 + minor, true
}

type zabbixNode struct {
	Name       string          `json:"name"`
	Status     json.RawMessage `json:"status"`
	LastAccess json.RawMessage `json:"lastaccess"`
}

// zabbixStale: etkin düğümün son erişimi bundan eskiyse sunucu süreci
// yanıt vermiyor sayılır (düğüm 5 sn'de bir yazar; saat farkına pay).
const zabbixStale = 5 * time.Minute

// zabbixNodesVerdict sunucu düğümlerini değerlendirir (saf); boş = sağlıklı.
// Durum: 0 bekleme, 1 durmuş, 2 erişilemez, 3 etkin.
func zabbixNodesVerdict(nodes []zabbixNode, now time.Time) string {
	if len(nodes) == 0 {
		return ""
	}
	for _, n := range nodes {
		if nagiosInt(n.Status) != 3 {
			continue
		}
		last := time.Unix(int64(nagiosInt(n.LastAccess)), 0)
		if age := now.Sub(last); age > zabbixStale {
			return fmt.Sprintf("Zabbix sunucu süreci %d dakikadır yanıt vermiyor: sorunlar güncellenmiyor", int(age.Minutes()))
		}
		return ""
	}
	return "Zabbix sunucu süreci çalışmıyor (etkin düğüm yok): sorunlar güncellenmiyor"
}

type zabbixProblem struct {
	Name         string          `json:"name"`
	Severity     json.RawMessage `json:"severity"`
	Acknowledged json.RawMessage `json:"acknowledged"`
	Suppressed   json.RawMessage `json:"suppressed"`
}

// zabbixVerdict açık sorunları değerlendirir (saf).
func zabbixVerdict(c ZabbixConfig, problems []zabbixProblem) (bool, string) {
	minSev := c.minSev()
	var bad []string
	handled := 0
	for _, p := range problems {
		sev := nagiosInt(p.Severity)
		if sev < minSev || sev > 5 {
			continue
		}
		if (nagiosInt(p.Acknowledged) != 0 || nagiosInt(p.Suppressed) != 0) && !c.IncludeHandled {
			handled++
			continue
		}
		name := strings.Join(strings.Fields(p.Name), " ")
		if name == "" {
			name = "?"
		}
		bad = append(bad, truncate(name, 80)+" ("+zabbixSeverity[sev]+")")
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Zabbix: %d sorun (en az %s): %s ve %d sorun daha", len(bad), zabbixSeverity[minSev], strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Zabbix: %d sorun (en az %s): %s", len(bad), zabbixSeverity[minSev], strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Zabbix çalışıyor: %d sorun (en az %s, sınır %d)", len(bad), zabbixSeverity[minSev], c.MaxDown)
	if handled > 0 {
		msg += "; " + fmt.Sprintf("onaylı ya da bakımda %d", handled)
	}
	return true, msg
}

type zabbixRPCError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
	Data    string `json:"data"`
}

func (zabbixChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ZabbixConfig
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
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	bearer, auth := false, false
	rpcErr := false // son çağrı Zabbix'in kendi hata yanıtıyla mı düştü
	id := 0
	// call bir JSON-RPC yöntemi çağırır; dönen ileti boş değilse hatadır.
	call := func(method string, params any, out any) string {
		id++
		rpcErr = false
		body := map[string]any{"jsonrpc": "2.0", "method": method, "params": params, "id": id}
		if auth && !bearer {
			body["auth"] = c.APIToken
		}
		b, _ := json.Marshal(body)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.URL+"/api_jsonrpc.php", bytes.NewReader(b))
		if err != nil {
			return "Zabbix isteği hazırlanamadı"
		}
		req.Header.Set("Content-Type", "application/json-rpc")
		if auth && bearer {
			req.Header.Set("Authorization", "Bearer "+c.APIToken)
		}
		resp, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return describeErr(ctx, err)
		}
		defer resp.Body.Close()
		data, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		var r struct {
			Result json.RawMessage `json:"result"`
			Error  *zabbixRPCError `json:"error"`
		}
		code := resp.StatusCode
		switch {
		case code == http.StatusNotFound:
			return "Zabbix API ucu bulunamadı (HTTP 404): adresi denetleyin (Zabbix web arayüzünün adresi, ör. https://sunucu/zabbix)"
		case code >= 300 && code < 400:
			return fmt.Sprintf("Zabbix yönlendirdi (HTTP %d): adresi https:// ile ve tam yoluyla yazın", code)
		case json.Unmarshal(data, &r) != nil || (r.Error == nil && r.Result == nil):
			if code != http.StatusOK {
				return fmt.Sprintf("Zabbix yanıtı HTTP %d", code)
			}
			return "Zabbix yanıtı okunamadı: adres Zabbix API'si değil olabilir"
		case r.Error != nil:
			rpcErr = true
			d := strings.ToLower(r.Error.Data + " " + r.Error.Message)
			if strings.Contains(d, "no permissions to call") {
				return "Zabbix API erişimi kapalı: belirtecin kullanıcısının rolünde API erişimini açın (Kullanıcılar > Kullanıcı rolleri; varsayılan rollerde kapalı olabilir)"
			}
			if strings.Contains(d, "authori") || strings.Contains(d, "re-login") || strings.Contains(d, "api token") {
				return "Zabbix API belirtecini reddetti: belirteci denetleyin (Kullanıcılar > API belirteçleri), süresi dolmamış ve kullanıcısı etkin olmalı"
			}
			return fmt.Sprintf("Zabbix hata döndürdü: %s", truncate(strings.Join(strings.Fields(r.Error.Message+" "+r.Error.Data), " "), 120))
		}
		if json.Unmarshal(r.Result, out) != nil {
			return "Zabbix yanıtı okunamadı: adres Zabbix API'si değil olabilir"
		}
		return ""
	}
	var version string
	if msg := call("apiinfo.version", map[string]any{}, &version); msg != "" {
		return fail(msg)
	}
	var ok bool
	if bearer, ok = zabbixBearer(version); !ok {
		return fail("Zabbix API belirteci 5.4 ve üstü sürüm ister")
	}
	auth = true
	// Sunucu süreci (6.0+ ha_node; tek sunucu da kayıtlıdır) durmuşsa ön
	// yüz veritabanındaki eski sorunları vermeyi sürdürür: düğüm durumu
	// okunur. hanode.get yalnız Super admin'e açık; yetki hatası atlanır.
	if v, ok := zabbixVer(version); ok && v >= 600 {
		var nodes []zabbixNode
		if msg := call("hanode.get", map[string]any{"output": []string{"name", "status", "lastaccess"}}, &nodes); msg == "" {
			if msg := zabbixNodesVerdict(nodes, time.Now()); msg != "" {
				return fail(msg)
			}
		} else if !rpcErr {
			return fail(msg)
		}
	}
	sevs := []int{}
	for i := c.minSev(); i <= 5; i++ {
		sevs = append(sevs, i)
	}
	params := map[string]any{
		"output":     []string{"eventid", "name", "severity", "acknowledged", "suppressed"},
		"severities": sevs,
		"recent":     false,
	}
	if c.Groups != "" {
		var groups []struct {
			ID   string `json:"groupid"`
			Name string `json:"name"`
		}
		if msg := call("hostgroup.get", map[string]any{"output": []string{"groupid", "name"}}, &groups); msg != "" {
			return fail(msg)
		}
		filter := strings.Split(c.Groups, ",")
		ids := []string{}
		for _, g := range groups {
			if netbirdMatch(filter, g.Name) {
				ids = append(ids, g.ID)
			}
		}
		if len(ids) == 0 {
			return fail("Zabbix: süzgece uyan ana makine grubu yok")
		}
		params["groupids"] = ids
	}
	var problems []zabbixProblem
	if msg := call("problem.get", params, &problems); msg != "" {
		return fail(msg)
	}
	// Hiç ana makine göremeyen kullanıcı (izinsiz kullanıcı grubu) her
	// zaman 0 sorun görür: sessiz yeşil yerine down.
	if len(problems) == 0 {
		hp := map[string]any{"countOutput": true}
		if ids, ok := params["groupids"]; ok {
			hp["groupids"] = ids
		}
		var n json.RawMessage
		if msg := call("host.get", hp, &n); msg != "" {
			return fail(msg)
		}
		if nagiosInt(n) == 0 {
			return fail("Zabbix: belirtecin kullanıcısı hiç ana makine göremiyor; kullanıcı grubunun ana makine grubu izinlerini denetleyin")
		}
	}
	up, msg := zabbixVerdict(c, problems)
	if !up {
		return fail(msg)
	}
	if v := strings.TrimSpace(version); v != "" && len(v) <= 20 && !strings.ContainsAny(v, "<>{} \t\r\n") {
		msg += "; " + fmt.Sprintf("Zabbix sürümü %s", v)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
