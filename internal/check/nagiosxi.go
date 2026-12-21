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

// Nagios XI izleyicisi (REST API v1). API anahtarı (apikey) sorgu
// parametresiyle GET <adres>/api/v1/objects/hoststatus ve servicestatus
// okunur: current_state 1 (DOWN) / 2 (UNREACHABLE) ana makine ve 2 (CRITICAL)
// servis sorunlu sayılır; warn_down açıksa 1 (WARNING) servis de. Onaylı
// (problem_has_been_acknowledged) ya da bakımdaki (scheduled_downtime_depth)
// sorunlar include_handled kapalıyken sayılmaz, iletide ayrıca sayılır. Sayı
// max_down sınırını aşarsa down, ilk 5 ad iletide. Ana makine süzgeci
// (virgülle, sonda * önek) hem ana makinelere hem servislerine uygulanır.
// GET /api/v1/system/status is_currently_running 0 ise çekirdek durmuştur
// (durumlar bayat): down. Yönlendirme izlenmez; anahtar adreste gittiği için
// hata iletilerine adres yazılmaz.

type NagiosXIConfig struct {
	URL            string `json:"url"` // ör. https://nagios.ornek.com/nagiosxi
	APIKey         string `json:"api_key,omitempty"`
	MaxDown        int    `json:"max_down"`
	WarnDown       bool   `json:"warn_down"`
	IncludeHandled bool   `json:"include_handled"`
	Hosts          string `json:"hosts,omitempty"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type nagiosXIChecker struct{}

func init() { Register("nagiosxi", nagiosXIChecker{}) }

func (nagiosXIChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NagiosXIConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/index.php", "/api/v1", "/api"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("Nagios XI adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Nagios XI adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if u.Path == "" {
		c.URL += "/nagiosxi"
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Nagios XI API anahtarı gerekli")
	}
	if strings.ContainsAny(c.APIKey, " \t\r\n&#?") || len(c.APIKey) > 512 {
		return nil, invalid("Nagios XI API anahtarı boşluk ya da & ? # içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Nagios XI sorun sınırı 0-100000 olmalı")
	}
	if c.Hosts, err = prtgNames(c.Hosts, "Nagios XI ana makine adı geçersiz: %s", "Nagios XI ana makine listesi en çok 100 ad"); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (nagiosXIChecker) Target(raw json.RawMessage) string {
	var c NagiosXIConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type nagiosObj struct {
	HostName    string          `json:"host_name"`
	Name        string          `json:"name"`
	ServiceDesc string          `json:"service_description"`
	DisplayName string          `json:"display_name"`
	State       json.RawMessage `json:"current_state"`
	Ack         json.RawMessage `json:"problem_has_been_acknowledged"`
	Downtime    json.RawMessage `json:"scheduled_downtime_depth"`
}

func nagiosInt(r json.RawMessage) int {
	n, _ := strconv.Atoi(strings.Trim(strings.TrimSpace(string(r)), `"`))
	return n
}

func (o nagiosObj) handled() bool { return nagiosInt(o.Ack) != 0 || nagiosInt(o.Downtime) > 0 }

func (o nagiosObj) service() string {
	for _, s := range []string{o.ServiceDesc, o.Name, o.DisplayName} {
		if s = strings.TrimSpace(s); s != "" {
			return s
		}
	}
	return "?"
}

// nagiosList hoststatus/servicestatus yanıtını açar (saf). Biçimler:
// {"recordcount":N,"<ad>":[...]}, eski {"<ad>list":{"<ad>":[...] ya da {...}}}
// ve {"error":"..."}. ok=false: tanınmayan yanıt.
func nagiosList(body []byte, name string) (objs []nagiosObj, apiErr string, ok bool) {
	var top map[string]json.RawMessage
	if json.Unmarshal(body, &top) != nil {
		return nil, "", false
	}
	if e, has := top["error"]; has {
		var s string
		json.Unmarshal(e, &s)
		if s == "" {
			s = string(e)
		}
		return nil, s, true
	}
	if inner, has := top[name+"list"]; has {
		top = nil
		if json.Unmarshal(inner, &top) != nil {
			return nil, "", false
		}
	}
	v, has := top[name]
	if !has {
		if _, rc := top["recordcount"]; rc {
			return nil, "", true
		}
		return nil, "", false
	}
	v = bytes.TrimSpace(v)
	switch {
	case len(v) > 0 && v[0] == '[':
		ok = json.Unmarshal(v, &objs) == nil
	case len(v) > 0 && v[0] == '{':
		var o nagiosObj
		ok = json.Unmarshal(v, &o) == nil
		objs = []nagiosObj{o}
	case string(v) == "null":
		ok = true
	}
	return objs, "", ok
}

var nagiosHostState = map[int]string{1: "DOWN", 2: "UNREACHABLE"}
var nagiosSvcState = map[int]string{1: "WARNING", 2: "CRITICAL", 3: "UNKNOWN"}

// nagiosXIVerdict ana makine ve servis durumlarını değerlendirir (saf).
func nagiosXIVerdict(c NagiosXIConfig, hosts, services []nagiosObj) (bool, string) {
	var filter []string
	if c.Hosts != "" {
		filter = strings.Split(c.Hosts, ",")
	}
	var bad []string
	nh, ns, badHosts, badSvcs, warn, unknown, handled := 0, 0, 0, 0, 0, 0, 0
	for _, h := range hosts {
		if !netbirdMatch(filter, h.HostName) {
			continue
		}
		nh++
		st, isBad := nagiosHostState[nagiosInt(h.State)]
		if !isBad {
			continue
		}
		if h.handled() && !c.IncludeHandled {
			handled++
			continue
		}
		badHosts++
		bad = append(bad, truncate(h.HostName, 60)+" ("+st+")")
	}
	for _, s := range services {
		if !netbirdMatch(filter, s.HostName) {
			continue
		}
		ns++
		code := nagiosInt(s.State)
		switch code {
		case 1:
			warn++
			if !c.WarnDown {
				continue
			}
		case 3:
			unknown++
			continue
		case 2:
		default:
			continue
		}
		if s.handled() && !c.IncludeHandled {
			handled++
			continue
		}
		badSvcs++
		bad = append(bad, truncate(s.HostName, 60)+" / "+truncate(s.service(), 60)+" ("+nagiosSvcState[code]+")")
	}
	if filter != nil && nh+ns == 0 {
		return false, "Nagios XI: süzgece uyan ana makine yok"
	}
	if len(bad) > c.MaxDown {
		if len(bad) > 5 {
			return false, fmt.Sprintf("Nagios XI: %d sorun (%d ana makine, %d servis): %s ve %d sorun daha", len(bad), badHosts, badSvcs, strings.Join(bad[:5], ", "), len(bad)-5)
		}
		return false, fmt.Sprintf("Nagios XI: %d sorun (%d ana makine, %d servis): %s", len(bad), badHosts, badSvcs, strings.Join(bad, ", "))
	}
	msg := fmt.Sprintf("Nagios XI çalışıyor: %d ana makine, %d servis", nh, ns)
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

// nagiosCore GET /api/v1/system/status yanıtından çekirdek durumu ve
// sürümü okur (saf). running=false yalnız is_currently_running açıkça 0 ise.
func nagiosCore(body []byte) (stopped bool, version string) {
	var st struct {
		Running json.RawMessage `json:"is_currently_running"`
		Version string          `json:"program_version"`
	}
	if json.Unmarshal(body, &st) != nil {
		return false, ""
	}
	r := strings.Trim(strings.TrimSpace(string(st.Running)), `"`)
	stopped = r == "0" || r == "false"
	v := strings.TrimSpace(st.Version)
	if len(v) > 40 || strings.ContainsAny(v, "<>{}\r\n\t ") {
		v = ""
	}
	return stopped, v
}

func (nagiosXIChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NagiosXIConfig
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
	get := func(path string) (int, string, []byte, error) {
		q := url.Values{}
		q.Set("apikey", c.APIKey)
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path+"?"+q.Encode(), nil)
		if err != nil {
			return 0, "", nil, errors.New("Nagios XI isteği hazırlanamadı")
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			// url.Error adresi (ve anahtarı) içerir: yalnız iç hata kalır.
			var ue *url.Error
			if errors.As(err, &ue) {
				err = ue.Err
			}
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	var ping int64
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	fetch := func(name string) ([]nagiosObj, string) {
		code, ctype, body, err := get("/api/v1/objects/" + name)
		if ping == 0 {
			ping = time.Since(start).Milliseconds()
		}
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		objs, apiErr, ok := nagiosList(body, name)
		switch {
		case code == http.StatusUnauthorized || strings.Contains(strings.ToLower(apiErr), "api key"):
			return nil, "Nagios XI API anahtarını reddetti: anahtarı denetleyin; anahtar kullanıcı hesabında (Hesabım > API anahtarı) görünür, kullanıcıya API erişimi verilmiş olmalı"
		case code == http.StatusForbidden:
			return nil, "Nagios XI erişimi reddetti (HTTP 403): kullanıcıya API erişimi ve izlenecek nesnelerde görme izni verin"
		case code == http.StatusNotFound:
			return nil, "Nagios XI API ucu bulunamadı (HTTP 404): adresi denetleyin (ör. https://sunucu/nagiosxi)"
		case code >= 300 && code < 400:
			return nil, fmt.Sprintf("Nagios XI yönlendirdi (HTTP %d): adresi https:// ile yazın", code)
		case code != http.StatusOK:
			return nil, fmt.Sprintf("Nagios XI yanıtı HTTP %d", code)
		case apiErr != "":
			return nil, fmt.Sprintf("Nagios XI hata döndürdü: %s", truncate(strings.Join(strings.Fields(apiErr), " "), 120))
		case !ok || !strings.Contains(strings.ToLower(ctype), "json"):
			return nil, "Nagios XI yanıtı okunamadı: adres Nagios XI API'si değil olabilir"
		}
		return objs, ""
	}
	hosts, msg := fetch("hoststatus")
	if msg != "" {
		return fail(msg)
	}
	services, msg := fetch("servicestatus")
	if msg != "" {
		return fail(msg)
	}
	up, msg := nagiosXIVerdict(c, hosts, services)
	if !up {
		return fail(msg)
	}
	if code, _, body, err := get("/api/v1/system/status"); err == nil && code == http.StatusOK {
		stopped, v := nagiosCore(body)
		if stopped {
			return fail("Nagios XI: Nagios çekirdeği çalışmıyor, durumlar güncel değil")
		}
		if v != "" {
			msg += "; " + fmt.Sprintf("Nagios Core %s", v)
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
