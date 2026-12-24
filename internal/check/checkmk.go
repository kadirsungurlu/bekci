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

// Checkmk izleyicisi (REST API, <site>/check_mk/api/1.0). Otomasyon
// kullanıcısıyla (Authorization: Bearer <kullanıcı> <parola>) önce GET
// /version (sürüm, kimlik denetimi), sonra GET
// /domain-types/host/collections/all (tümü, az sütun) ve GET
// /domain-types/service/collections/all (query state != 0, yalnız
// sorunlular) okunur. state 1 olan ana makine DOWN, 2 UNREACHABLE; state 2
// olan servis CRIT sorunludur; warn_down açıksa state 1 (WARN) servis de.
// Onaylı (acknowledged) ya da bakımdaki (scheduled_downtime_depth > 0)
// sorunlar include_handled kapalıyken sayılmaz, iletide ayrıca sayılır. Sayı
// max_down sınırını aşarsa down, ilk 5 ad iletide. Ana makine süzgeci
// (virgülle, sonda * önek) servislere de uygulanır. Yönlendirme izlenmez;
// parola iletiye yazılmaz.

type CheckmkConfig struct {
	URL            string `json:"url"` // ör. https://checkmk.ornek.com/mysite
	Username       string `json:"username"`
	Password       string `json:"password,omitempty"`
	MaxDown        int    `json:"max_down"`
	WarnDown       bool   `json:"warn_down"`
	IncludeHandled bool   `json:"include_handled"`
	Hosts          string `json:"hosts,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type checkmkChecker struct{}

func init() { Register("checkmk", checkmkChecker{}) }

func (checkmkChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CheckmkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Tarayıcıdan kopyalanan /<site>/check_mk/index.py?start_url=... köke iner (SAĞLAM-40).
	c.URL = strings.TrimRight(panoKoku(c.URL, "check_mk"), "/")
	for _, suf := range []string{"/api/1.0", "/check_mk"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, suf), "/")
	}
	if c.URL == "" {
		return nil, invalid("Checkmk adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Checkmk adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.Trim(u.Path, "/") == "" {
		return nil, invalid("Checkmk adresine site adını ekleyin (ör. https://checkmk.ornek.com/mysite)")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("Checkmk otomasyon kullanıcısı ve parolası gerekli")
	}
	if len(c.Username) > 200 || len(c.Password) > 512 || strings.ContainsAny(c.Username, " \t\r\n") || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("Checkmk kullanıcı adı ya da parolası geçersiz")
	}
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Checkmk sorun sınırı 0-100000 olmalı")
	}
	if c.Hosts, err = prtgNames(c.Hosts, "Checkmk ana makine adı geçersiz: %s", "Checkmk ana makine listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (checkmkChecker) Target(raw json.RawMessage) string {
	var c CheckmkConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type checkmkObj struct {
	ID  string `json:"id"`
	Ext struct {
		Name        string  `json:"name"`
		HostName    string  `json:"host_name"`
		Description string  `json:"description"`
		State       float64 `json:"state"`
		Ack         float64 `json:"acknowledged"`
		Downtime    float64 `json:"scheduled_downtime_depth"`
	} `json:"extensions"`
}

func (o checkmkObj) handled() bool { return o.Ext.Ack > 0 || o.Ext.Downtime > 0 }

func (o checkmkObj) host() string {
	for _, s := range []string{o.Ext.HostName, o.Ext.Name, o.ID} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return "?"
}

func (o checkmkObj) service() string {
	if s := strings.TrimSpace(o.Ext.Description); s != "" {
		return s
	}
	return "?"
}

// checkmkVerdict ana makineleri ve sorunlu servisleri değerlendirir (saf).
func checkmkVerdict(c CheckmkConfig, hosts, services []checkmkObj) (bool, string) {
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
		st := ""
		switch h.Ext.State {
		case 1:
			st = "DOWN"
		case 2:
			st = "UNREACHABLE"
		default:
			continue
		}
		if h.handled() && !c.IncludeHandled {
			handled++
			continue
		}
		badHosts++
		bad = append(bad, truncate(h.host(), 60)+" ("+st+")")
	}
	for _, s := range services {
		if !netbirdMatch(filter, s.host()) {
			continue
		}
		st := ""
		switch s.Ext.State {
		case 1:
			warn++
			if !c.WarnDown {
				continue
			}
			st = "WARN"
		case 2:
			st = "CRIT"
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
		return false, "Checkmk: süzgece uyan ana makine yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Checkmk: %d sorun (%d ana makine, %d servis): %s ve %d sorun daha", len(bad), badHosts, badSvcs, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Checkmk: %d sorun (%d ana makine, %d servis): %s", len(bad), badHosts, badSvcs, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Checkmk çalışıyor: %d ana makine", nh)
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

// checkmkVersion GET /version yanıtından sürümü okur (saf).
func checkmkVersion(body []byte) string {
	var st struct {
		Versions struct {
			Checkmk string `json:"checkmk"`
		} `json:"versions"`
		Edition string `json:"edition"`
	}
	if json.Unmarshal(body, &st) != nil {
		return ""
	}
	v := strings.TrimSpace(st.Versions.Checkmk)
	if v == "" || len(v) > 40 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		return ""
	}
	if e := strings.TrimSpace(st.Edition); e != "" && len(e) <= 10 && !strings.ContainsAny(e, "<>{}\r\n\t ") {
		v += " " + e
	}
	return v
}

func (checkmkChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CheckmkConfig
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
	base := c.URL + "/check_mk/api/1.0"
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	get := func(path string, q url.Values) ([]byte, string) {
		u := base + path
		if len(q) > 0 {
			u += "?" + q.Encode()
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
		if err != nil {
			return nil, "Checkmk isteği hazırlanamadı"
		}
		req.Header.Set("Authorization", "Bearer "+c.Username+" "+c.Password)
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
			return nil, "Checkmk kimliği reddetti (HTTP 401): otomasyon kullanıcısının adını ve parolasını (automation secret) denetleyin"
		case code == http.StatusForbidden:
			return nil, "Checkmk erişimi reddetti (HTTP 403): kullanıcının ana makine ve servisleri görme iznini denetleyin"
		case code == http.StatusNotFound:
			return nil, "Checkmk API ucu bulunamadı (HTTP 404): adresi ve site adını denetleyin (ör. https://sunucu/mysite)"
		case code >= 300 && code < 400:
			return nil, fmt.Sprintf("Checkmk yönlendirdi (HTTP %d): adresi https:// ile ve site adıyla yazın", code)
		case code != http.StatusOK:
			return nil, fmt.Sprintf("Checkmk yanıtı HTTP %d", code)
		case !strings.Contains(strings.ToLower(resp.Header.Get("Content-Type")), "json"):
			return nil, "Checkmk yanıtı okunamadı: adres Checkmk REST API'si değil olabilir"
		}
		return body, ""
	}
	objects := func(kind string, q url.Values) ([]checkmkObj, string) {
		body, msg := get("/domain-types/"+kind+"/collections/all", q)
		if msg != "" {
			return nil, msg
		}
		var r struct {
			Value *[]checkmkObj `json:"value"`
		}
		if json.Unmarshal(body, &r) != nil || r.Value == nil {
			return nil, "Checkmk yanıtı okunamadı: adres Checkmk REST API'si değil olabilir"
		}
		return *r.Value, ""
	}
	body, msg := get("/version", nil)
	if msg != "" {
		return fail(msg)
	}
	version := checkmkVersion(body)
	hq := url.Values{"columns": {"name", "state", "acknowledged", "scheduled_downtime_depth"}}
	hosts, msg := objects("host", hq)
	if msg != "" {
		return fail(msg)
	}
	sq := url.Values{
		"columns": {"host_name", "description", "state", "acknowledged", "scheduled_downtime_depth"},
		"query":   {`{"op":"!=","left":"state","right":"0"}`},
	}
	services, msg := objects("service", sq)
	if msg != "" {
		return fail(msg)
	}
	up, msg := checkmkVerdict(c, hosts, services)
	if !up {
		return fail(msg)
	}
	if version != "" {
		msg += "; " + fmt.Sprintf("Checkmk sürümü %s", version)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
