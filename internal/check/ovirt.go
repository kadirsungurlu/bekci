package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// oVirt / Oracle Linux Virtualization Manager izleyicisi. GET
// /ovirt-engine/api/hosts Basic kimlik (kullanici@alan, ör. admin@internal)
// ve "Accept: application/json" ile okunur. Durumu "up" olmayan ve bakımda
// (maintenance, preparing_for_maintenance) olmayan ana makine sayısı
// max_down sınırını aşarsa down; ilk 5 ad durumuyla iletide. Bakımdakiler
// yalnız iletide sayılır. hosts (virgülle, sonda * önek) süzgeci ana makine
// adına uygulanır; uyan yoksa down. Sağlıklıyken GET /ovirt-engine/api
// sürümü iletiye eklenir. Yönlendirme izlenmez (SSO girişine düşmesin).

type OVirtConfig struct {
	URL       string `json:"url"` // ör. https://engine.ornek.com
	Username  string `json:"username"`
	Password  string `json:"password,omitempty"`
	MaxDown   int    `json:"max_down"`
	Hosts     string `json:"hosts,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type ovirtChecker struct{}

func init() { Register("ovirt", ovirtChecker{}) }

func (ovirtChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c OVirtConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "ovirt-engine")
	for _, s := range []string{"/api", "/web-ui"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("oVirt adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("oVirt adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("oVirt kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, ": \t\r\n") || len(c.Username) > 256 {
		return nil, invalid("oVirt kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("oVirt çalışmayan ana makine sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Hosts)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("oVirt ana makine adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("oVirt ana makine listesi en çok 100 ad")
	}
	c.Hosts = strings.Join(parts, ",")
	return encode(c), nil
}

func (ovirtChecker) Target(raw json.RawMessage) string {
	var c OVirtConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type ovirtHost struct {
	Name   string `json:"name"`
	Status string `json:"status"`
}

// ovirtVerdict ana makine listesini değerlendirir (saf).
func ovirtVerdict(c OVirtConfig, hosts []ovirtHost) (bool, string) {
	var names []string
	if c.Hosts != "" {
		names = strings.Split(c.Hosts, ",")
	}
	var bad []string
	total, maint := 0, 0
	for _, h := range hosts {
		if names != nil && !netbirdMatch(names, h.Name) {
			continue
		}
		total++
		switch st := strings.ToLower(h.Status); st {
		case "up":
		case "maintenance", "preparing_for_maintenance":
			maint++
		default:
			if st == "" {
				st = "?"
			}
			bad = append(bad, truncate(h.Name, 60)+" ("+truncate(st, 30)+")")
		}
	}
	if names != nil && total == 0 {
		return false, "oVirt: süzgece uyan ana makine yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("oVirt: %d/%d ana makine çalışmıyor: %s ve %d ana makine daha", len(bad), total, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("oVirt: %d/%d ana makine çalışmıyor: %s", len(bad), total, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("oVirt çalışıyor: %d ana makine", total)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("çalışmayan %d (sınır %d)", len(bad), c.MaxDown)
	}
	if maint > 0 {
		msg += "; " + fmt.Sprintf("bakımda %d", maint)
	}
	return true, msg
}

// ovirtVersion GET /ovirt-engine/api yanıtından sürümü okur.
func ovirtVersion(body []byte) string {
	var resp struct {
		ProductInfo struct {
			Version struct {
				FullVersion string `json:"full_version"`
			} `json:"version"`
		} `json:"product_info"`
	}
	if json.Unmarshal(body, &resp) != nil {
		return ""
	}
	v := strings.TrimSpace(resp.ProductInfo.Version.FullVersion)
	if v == "" || len(v) > 60 || strings.ContainsAny(v, "<>{}\r\n\t") {
		return ""
	}
	return v
}

func (ovirtChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c OVirtConfig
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
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Version", "4")
		req.SetBasicAuth(c.Username, c.Password)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/ovirt-engine/api/hosts", 32<<20)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized && (strings.Contains(string(body), "server_error:") || strings.Contains(string(body), "org.springframework.dao.")):
		// Motorun veritabanı kapalıyken ya da bağlantısı kopukken SSO da 401 döndürür (4.5.7'de görüldü).
		return fail("oVirt kimliği denetleyemedi (HTTP 401): motorun veritabanı ya da oturum hizmeti çalışmıyor olabilir")
	case code == http.StatusUnauthorized && strings.Contains(string(body), "not authorized to perform login"):
		return fail("oVirt girişe izin vermedi (HTTP 401): kullanıcıya ReadOnlyAdmin rolü verin")
	case code == http.StatusUnauthorized:
		return fail("oVirt kimliği reddetti (HTTP 401): kullanıcı adını kullanici@alan biçiminde verin, ör. admin@internal")
	case code == http.StatusForbidden:
		return fail("oVirt erişimi reddetti (HTTP 403): kullanıcıya ana makineleri görme izni verin")
	case code == http.StatusNotFound:
		return fail("oVirt API ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("oVirt yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("oVirt yanıtı HTTP %d", code))
	}
	// Boş koleksiyonda oVirt {} döndürür; "host" yoksa liste boştur.
	var resp struct {
		Host []ovirtHost `json:"host"`
	}
	var probe map[string]json.RawMessage
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &probe) != nil || json.Unmarshal(body, &resp) != nil {
		return fail("oVirt yanıtı okunamadı: adres oVirt Engine API'si değil olabilir")
	}
	up, msg := ovirtVerdict(c, resp.Host)
	if !up {
		return fail(msg)
	}
	v := ""
	if vc, _, vb, err := get("/ovirt-engine/api", 64<<10); err == nil && vc == http.StatusOK {
		v = ovirtVersion(vb)
	}
	if v != "" {
		msg += "; " + fmt.Sprintf("oVirt sürümü %s", v)
	} else if _, ok := probe["host"]; !ok {
		// Boş koleksiyon ({}) ancak API kökü oVirt olduğunu doğrularsa kabul edilir.
		return fail("oVirt beklenmeyen yanıt: ana makine listesi boş ve API kökü oVirt sürümü vermedi")
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
