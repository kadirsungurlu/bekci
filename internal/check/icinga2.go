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

// Icinga 2 izleyicisi (REST API, varsayılan port 5665). API kullanıcısıyla
// (Basic) önce GET /v1/status/IcingaApplication (sürüm, kimlik denetimi),
// sonra GET /v1/objects/hosts (tümü, az alan) ve GET /v1/objects/services
// (filter service.state!=0, yalnız sorunlular) okunur. state 1 olan ana
// makine DOWN (last_reachable false ise UNREACHABLE), state 2 olan servis
// CRITICAL sorunludur; warn_down açıksa state 1 (WARNING) servis de.
// Onaylı (acknowledgement > 0) ya da bakımdaki (downtime_depth > 0) sorunlar
// include_handled kapalıyken sayılmaz, iletide ayrıca sayılır. Sayı max_down
// sınırını aşarsa down, ilk 5 ad iletide. Ana makine süzgeci (virgülle,
// sonda * önek) servislere de uygulanır. Yönlendirme izlenmez; parola
// iletiye yazılmaz.

type Icinga2Config struct {
	URL            string `json:"url"` // ör. https://icinga.ornek.com:5665
	Username       string `json:"username"`
	Password       string `json:"password,omitempty"`
	MaxDown        int    `json:"max_down"`
	WarnDown       bool   `json:"warn_down"`
	IncludeHandled bool   `json:"include_handled"`
	Hosts          string `json:"hosts,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type icinga2Checker struct{}

func init() { Register("icinga2", icinga2Checker{}) }

func (icinga2Checker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c Icinga2Config
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, "/v1"), "/")
	if c.URL == "" {
		return nil, invalid("Icinga 2 adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Icinga 2 adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if u.Port() == "" && u.Path == "" {
		c.URL += ":5665"
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("Icinga 2 API kullanıcısı ve parolası gerekli")
	}
	if len(c.Username) > 200 || len(c.Password) > 512 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Icinga 2 kullanıcı adı ya da parolası geçersiz")
	}
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Icinga 2 sorun sınırı 0-100000 olmalı")
	}
	if c.Hosts, err = prtgNames(c.Hosts, "Icinga 2 ana makine adı geçersiz: %s", "Icinga 2 ana makine listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (icinga2Checker) Target(raw json.RawMessage) string {
	var c Icinga2Config
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type icingaObj struct {
	Name  string `json:"name"`
	Attrs struct {
		Name          string  `json:"name"`
		DisplayName   string  `json:"display_name"`
		HostName      string  `json:"host_name"`
		State         float64 `json:"state"`
		Ack           float64 `json:"acknowledgement"`
		Downtime      float64 `json:"downtime_depth"`
		LastReachable *bool   `json:"last_reachable"`
	} `json:"attrs"`
}

func (o icingaObj) handled() bool { return o.Attrs.Ack > 0 || o.Attrs.Downtime > 0 }

func (o icingaObj) host() string {
	if o.Attrs.HostName != "" {
		return o.Attrs.HostName
	}
	if o.Attrs.Name != "" {
		return o.Attrs.Name
	}
	return o.Name
}

func (o icingaObj) service() string {
	for _, s := range []string{o.Attrs.DisplayName, o.Attrs.Name} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	if _, after, ok := strings.Cut(o.Name, "!"); ok {
		return after
	}
	return "?"
}

// icinga2Verdict ana makineleri ve sorunlu servisleri değerlendirir (saf).
func icinga2Verdict(c Icinga2Config, hosts, services []icingaObj) (bool, string) {
	var filter []string
	if c.Hosts != "" {
		filter = strings.Split(c.Hosts, ",")
	}
	var bad []string
	nh, badHosts, badSvcs, warn, unknown, handled := 0, 0, 0, 0, 0, 0
	for _, h := range hosts {
		if !netbirdMatch(filter, h.host()) {
			continue
		}
		nh++
		if h.Attrs.State != 1 {
			continue
		}
		if h.handled() && !c.IncludeHandled {
			handled++
			continue
		}
		st := "DOWN"
		if h.Attrs.LastReachable != nil && !*h.Attrs.LastReachable {
			st = "UNREACHABLE"
		}
		badHosts++
		bad = append(bad, truncate(h.host(), 60)+" ("+st+")")
	}
	for _, s := range services {
		if !netbirdMatch(filter, s.host()) {
			continue
		}
		st := ""
		switch s.Attrs.State {
		case 1:
			warn++
			if !c.WarnDown {
				continue
			}
			st = "WARNING"
		case 2:
			st = "CRITICAL"
		case 3:
			unknown++
			continue
		default:
			continue
		}
		if s.handled() && !c.IncludeHandled {
			handled++
			continue
		}
		badSvcs++
		bad = append(bad, truncate(s.host(), 60)+" / "+truncate(s.service(), 60)+" ("+st+")")
	}
	if filter != nil && nh == 0 {
		return false, "Icinga 2: süzgece uyan ana makine yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Icinga 2: %d sorun (%d ana makine, %d servis): %s ve %d sorun daha", len(bad), badHosts, badSvcs, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Icinga 2: %d sorun (%d ana makine, %d servis): %s", len(bad), badHosts, badSvcs, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Icinga 2 çalışıyor: %d ana makine", nh)
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("sorunlu %d (sınır %d)", len(bad), c.MaxDown)
	}
	if warn > 0 && !c.WarnDown {
		msg += "; " + fmt.Sprintf("uyarı %d", warn)
	}
	if unknown > 0 {
		msg += "; " + fmt.Sprintf("bilinmeyen %d", unknown)
	}
	if handled > 0 {
		msg += "; " + fmt.Sprintf("onaylı ya da bakımda %d", handled)
	}
	return true, msg
}

// icinga2Version /v1/status/IcingaApplication yanıtından sürümü okur (saf).
func icinga2Version(body []byte) string {
	var st struct {
		Results []struct {
			Status struct {
				App struct {
					App struct {
						Version string `json:"version"`
					} `json:"app"`
				} `json:"icingaapplication"`
			} `json:"status"`
		} `json:"results"`
	}
	if json.Unmarshal(body, &st) != nil || len(st.Results) == 0 {
		return ""
	}
	v := strings.TrimSpace(st.Results[0].Status.App.App.Version)
	if len(v) > 40 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	return v
}

func (icinga2Checker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c Icinga2Config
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
	get := func(path string, q url.Values) ([]byte, string) {
		u := c.URL + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, "Icinga 2 isteği hazırlanamadı"
		}
		req.SetBasicAuth(c.Username, c.Password)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized:
			return nil, "Icinga 2 kimliği reddetti (HTTP 401): api-users.conf içindeki ApiUser adını ve parolasını denetleyin"
		case code == http.StatusForbidden:
			return nil, "Icinga 2 erişimi reddetti (HTTP 403): ApiUser izinlerine status/query, objects/query/Host ve objects/query/Service ekleyin"
		case code == http.StatusNotFound:
			return nil, "Icinga 2 API ucu bulunamadı (HTTP 404): adresi denetleyin (ör. https://sunucu:5665)"
		case code >= 300 && code < 400:
			return nil, fmt.Sprintf("Icinga 2 yönlendirdi (HTTP %d): adresi https:// ile yazın", code)
		case code != http.StatusOK:
			return nil, fmt.Sprintf("Icinga 2 yanıtı HTTP %d", code)
		case !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json"):
			return nil, "Icinga 2 yanıtı okunamadı: adres Icinga 2 API'si değil olabilir"
		}
		return body, ""
	}
	objects := func(kind string, q url.Values) ([]icingaObj, string) {
		body, msg := get("/v1/objects/"+kind, q)
		if msg != "" {
			return nil, msg
		}
		var r struct {
			Results *[]icingaObj `json:"results"`
		}
		if json.Unmarshal(body, &r) != nil || r.Results == nil {
			return nil, "Icinga 2 yanıtı okunamadı: adres Icinga 2 API'si değil olabilir"
		}
		return *r.Results, ""
	}
	body, msg := get("/v1/status/IcingaApplication", nil)
	if msg != "" {
		return fail(msg)
	}
	version := icinga2Version(body)
	hq := url.Values{"attrs": {"name", "display_name", "state", "acknowledgement", "downtime_depth", "last_reachable"}}
	hosts, msg := objects("hosts", hq)
	if msg != "" {
		return fail(msg)
	}
	sq := url.Values{
		"attrs":  {"name", "display_name", "host_name", "state", "acknowledgement", "downtime_depth"},
		"filter": {"service.state!=0"},
	}
	services, msg := objects("services", sq)
	if msg != "" {
		return fail(msg)
	}
	up, msg := icinga2Verdict(c, hosts, services)
	if !up {
		return fail(msg)
	}
	if version != "" {
		msg += "; " + fmt.Sprintf("Icinga sürümü %s", version)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
