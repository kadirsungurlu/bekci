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

// UniFi Network izleyicisi (yerel Integration API). X-API-KEY başlığıyla
// GET <url>/proxy/network/integration/v1/sites okunur (UniFi OS konsolu);
// 404 dönerse kendi barındırılan Network uygulaması için <url>/integration/v1
// denenir. Her sitenin /sites/{id}/devices listesinde durumu ONLINE (ya da
// UPDATING) olmayan benimsenmiş cihaz sorunlu sayılır; PENDING_ADOPTION
// sayılmaz. Sorunlu sayısı max_offline sınırını aşarsa down, ilk 5 ad
// durumuyla iletide. sites ve devices süzgeçleri (virgülle, sonda * önek)
// site adına/iç adına ve cihaz adına uygulanır. Sürüm /v1/info'dan en iyi
// çabayla. Yönlendirme izlenmez.

type UniFiConfig struct {
	URL        string `json:"url"` // ör. https://192.168.1.1
	APIKey     string `json:"api_key,omitempty"`
	MaxOffline int    `json:"max_offline"`
	Sites      string `json:"sites,omitempty"`
	Devices    string `json:"devices,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type unifiChecker struct{}

func init() { Register("unifi", unifiChecker{}) }

func unifiFilter(s, what string) (string, error) {
	parts := argocdList(s)
	for _, p := range parts {
		if len(p) > 255 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return "", invalid("UniFi %s adı geçersiz: %s", what, p)
		}
	}
	if len(parts) > 100 {
		return "", invalid("UniFi %s listesi en çok 100 ad", what)
	}
	return strings.Join(parts, ","), nil
}

func (unifiChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c UniFiConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "proxy", "network", "integration", "manage")
	if c.URL == "" {
		return nil, invalid("UniFi adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("UniFi adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("UniFi API anahtarı gerekli")
	}
	if strings.ContainsAny(c.APIKey, " \t\r\n") || len(c.APIKey) > 512 {
		return nil, invalid("UniFi API anahtarı boşluk içermemeli")
	}
	if c.MaxOffline < 0 || c.MaxOffline > 10000 {
		return nil, invalid("UniFi çevrimdışı cihaz sınırı 0-10000 olmalı")
	}
	if c.Sites, err = unifiFilter(c.Sites, "site"); err != nil {
		return nil, err
	}
	if c.Devices, err = unifiFilter(c.Devices, "cihaz"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (unifiChecker) Target(raw json.RawMessage) string {
	var c UniFiConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type unifiSite struct {
	ID                string `json:"id"`
	Name              string `json:"name"`
	InternalReference string `json:"internalReference"`
}

type unifiDevice struct {
	Name       string `json:"name"`
	Model      string `json:"model"`
	MacAddress string `json:"macAddress"`
	State      string `json:"state"`
}

type unifiPage[T any] struct {
	Count      int  `json:"count"`
	TotalCount int  `json:"totalCount"`
	Data       *[]T `json:"data"`
}

// unifiDeviceBad cihazın sorunlu olup olmadığını ve sayılıp sayılmadığını söyler (saf).
func unifiDeviceBad(state string) (counted, bad bool) {
	switch strings.ToUpper(strings.TrimSpace(state)) {
	case "PENDING_ADOPTION":
		return false, false
	case "ONLINE", "UPDATING":
		return true, false
	}
	return true, true
}

// unifiVerdict cihaz listesini değerlendirir (saf). devs her site için ayrı
// listedir; multi true ise ada site adı eklenir.
func unifiVerdict(c UniFiConfig, sites []unifiSite, devs [][]unifiDevice) (bool, string) {
	var names []string
	if c.Devices != "" {
		names = strings.Split(c.Devices, ",")
	}
	var bad []string
	total := 0
	for i, list := range devs {
		for _, d := range list {
			name := strings.TrimSpace(d.Name)
			if name == "" {
				name = strings.TrimSpace(d.MacAddress)
			}
			if name == "" {
				name = strings.TrimSpace(d.Model)
			}
			if names != nil && !netbirdMatch(names, name) {
				continue
			}
			counted, isBad := unifiDeviceBad(d.State)
			if !counted {
				continue
			}
			total++
			if !isBad {
				continue
			}
			label := truncate(name, 60)
			if len(sites) > 1 {
				label = truncate(sites[i].Name, 40) + "/" + label
			}
			st := strings.ToUpper(strings.TrimSpace(d.State))
			if st == "" {
				st = "?"
			}
			bad = append(bad, label+" ("+truncate(st, 30)+")")
		}
	}
	if names != nil && total == 0 {
		return false, "UniFi: süzgece uyan cihaz yok"
	}
	if len(bad) > c.MaxOffline {
		if len(bad) > 5 {
			return false, fmt.Sprintf("UniFi: %d/%d cihaz çevrimdışı: %s ve %d cihaz daha", len(bad), total, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("UniFi: %d/%d cihaz çevrimdışı: %s", len(bad), total, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("UniFi çalışıyor: %d site, %d cihaz", len(sites), total)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("çevrimdışı %d (sınır %d)", len(bad), c.MaxOffline)
	}
	return true, msg
}

func (unifiChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c UniFiConfig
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
	base := c.URL + "/proxy/network/integration/v1"
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("X-API-KEY", c.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	code, ctype, body, err := get("/sites?limit=200", 4<<20)
	if err == nil && code == http.StatusNotFound {
		base = c.URL + "/integration/v1"
		code, ctype, body, err = get("/sites?limit=200", 4<<20)
	}
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	check := func(code int, ctype string, body []byte, out any) string {
		switch {
		case code == http.StatusUnauthorized:
			return "UniFi kimliği reddetti (HTTP 401): API anahtarını denetleyin"
		case code == http.StatusForbidden:
			return "UniFi erişimi reddetti (HTTP 403): anahtar geçersiz ya da Network uygulamasında (Settings > Control Plane > Integrations) açılmamış"
		case code == http.StatusNotFound:
			return "UniFi API ucu bulunamadı (HTTP 404): adresi denetleyin; Network 9.0 ya da sonrası gerekir"
		case code == http.StatusBadRequest && strings.HasPrefix(c.URL, "http://"):
			return "UniFi isteği reddetti (HTTP 400): bu port TLS bekliyor olabilir, adresi https:// ile yazın"
		case code >= 300 && code < 400:
			return fmt.Sprintf("UniFi yönlendirdi (HTTP %d): adresi https:// ile yazın", code)
		case code != http.StatusOK:
			return fmt.Sprintf("UniFi yanıtı HTTP %d", code)
		case !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, out) != nil:
			return "UniFi yanıtı okunamadı: adres UniFi Network API'si değil olabilir"
		}
		return ""
	}
	var sp unifiPage[unifiSite]
	if m := check(code, ctype, body, &sp); m != "" {
		return fail(m)
	}
	if sp.Data == nil {
		return fail("UniFi yanıtı okunamadı: adres UniFi Network API'si değil olabilir")
	}
	var siteFilter []string
	if c.Sites != "" {
		siteFilter = strings.Split(c.Sites, ",")
	}
	var sites []unifiSite
	for _, s := range *sp.Data {
		if siteFilter != nil && !netbirdMatch(siteFilter, s.Name) && !netbirdMatch(siteFilter, s.InternalReference) {
			continue
		}
		if s.ID == "" || strings.ContainsAny(s.ID, "/?#% ") {
			continue
		}
		sites = append(sites, s)
	}
	if len(sites) == 0 {
		if siteFilter != nil {
			return fail("UniFi: süzgece uyan site yok")
		}
		return fail("UniFi: site bulunamadı")
	}
	if len(sites) > 50 {
		sites = sites[:50]
	}
	devs := make([][]unifiDevice, len(sites))
	for i, s := range sites {
		for offset, page := 0, 0; page < 50; page++ {
			code, ctype, body, err := get(fmt.Sprintf("/sites/%s/devices?offset=%d&limit=200", s.ID, offset), 8<<20)
			if err != nil {
				r := down(describeErr(ctx, err))
				r.PingMs = ping
				return r
			}
			var dp unifiPage[unifiDevice]
			if m := check(code, ctype, body, &dp); m != "" {
				return fail(m)
			}
			if dp.Data == nil {
				return fail("UniFi yanıtı okunamadı: adres UniFi Network API'si değil olabilir")
			}
			devs[i] = append(devs[i], *dp.Data...)
			offset += len(*dp.Data)
			if len(*dp.Data) == 0 || offset >= dp.TotalCount {
				break
			}
		}
	}
	up, msg := unifiVerdict(c, sites, devs)
	if !up {
		return fail(msg)
	}
	ic, ict, ib, ierr := get("/info", 1<<20)
	var info struct {
		ApplicationVersion string `json:"applicationVersion"`
	}
	if ierr == nil && ic == http.StatusOK && strings.Contains(strings.ToLower(ict), "json") && json.Unmarshal(ib, &info) == nil {
		if v := strings.TrimSpace(info.ApplicationVersion); v != "" && len(v) <= 60 && !strings.ContainsAny(v, "<>{}\r\n\t ") {
			msg += "; " + fmt.Sprintf("UniFi Network sürümü %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
