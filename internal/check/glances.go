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

// Glances (glances -w, varsayılan 61208). v5: GET /api/5/alert/incidents
// {"is_initializing":..,"incidents":[{"plugin":"mem","field":"percent","level":"critical",
// "ongoing":true}]} (/api/5/alert ham geçiş günlüğüdür, kullanılmaz). 404'te v4 /api/4/alert:
// nesne listesi [{"begin":..,"end":-1,"state":"CRITICAL","type":"MEM","max":92.1,..}],
// v3 (/api/3/alert, 404'te geri dönülür) dizi listesi [begin, end, state, type, max, ...].
// end -1 (bitmemiş) uyarılar sayılır: CRITICAL çalışmıyor, WARNING iletide, warn_down açıksa
// çalışmıyor. Tür süzgeci: virgülle (MEM, CPU, LOAD, FS...), sonda * önek. --password ile
// korunuyorsa Basic kimlik (kullanıcı varsayılan glances). Sağlıklıyken /api/N/system
// ana makine adı iletiye eklenir. Yönlendirme izlenmez.

type GlancesConfig struct {
	URL       string `json:"url"` // ör. http://sunucu:61208
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	Types     string `json:"types,omitempty"` // virgülle uyarı türü, sonda * önek
	WarnDown  bool   `json:"warn_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type glancesChecker struct{}

func init() { Register("glances", glancesChecker{}) }

func (glancesChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GlancesConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/api/5/alert/incidents", "/api/5", "/api/4", "/api/3")
	if c.URL == "" {
		return nil, invalid("Glances adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Glances adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 200 || strings.ContainsAny(c.Username, ":\r\n") || len(c.Password) > 1024 {
		return nil, invalid("Glances kullanıcı adı ya da parolası geçersiz")
	}
	if c.Password != "" && c.Username == "" {
		c.Username = "glances"
	}
	var parts []string
	for _, p := range strings.Split(c.Types, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 500 {
		return nil, invalid("Glances tür süzgeci çok uzun")
	}
	c.Types = strings.Join(parts, ",")
	return encode(c), nil
}

func (glancesChecker) Target(raw json.RawMessage) string {
	var c GlancesConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type glancesAlert struct {
	End    float64
	State  string
	Type   string
	Max    float64
	Detail string // v5: anahtar ve alan (ör. "/ percent")
}

// glancesAlerts v4 nesne ve v3 dizi biçimlerini okur.
func glancesAlerts(body []byte) ([]glancesAlert, bool) {
	var items []json.RawMessage
	if json.Unmarshal(body, &items) != nil {
		return nil, false
	}
	out := make([]glancesAlert, 0, len(items))
	for _, it := range items {
		var o struct {
			End   *float64 `json:"end"`
			State string   `json:"state"`
			Type  string   `json:"type"`
			Max   float64  `json:"max"`
		}
		if json.Unmarshal(it, &o) == nil && o.End != nil {
			out = append(out, glancesAlert{End: *o.End, State: o.State, Type: o.Type, Max: o.Max})
			continue
		}
		var a []json.RawMessage
		if json.Unmarshal(it, &a) != nil || len(a) < 4 {
			return nil, false
		}
		var g glancesAlert
		if json.Unmarshal(a[1], &g.End) != nil || json.Unmarshal(a[2], &g.State) != nil || json.Unmarshal(a[3], &g.Type) != nil {
			return nil, false
		}
		if len(a) > 4 {
			json.Unmarshal(a[4], &g.Max)
		}
		out = append(out, g)
	}
	return out, true
}

// glancesIncidents v5 olay zarfını okur; başlangıçta (is_initializing) liste henüz boştur.
func glancesIncidents(body []byte) (alerts []glancesAlert, initializing, ok bool) {
	var r struct {
		Initializing bool `json:"is_initializing"`
		Incidents    []struct {
			Plugin  string  `json:"plugin"`
			Key     *string `json:"key"`
			Field   string  `json:"field"`
			Level   string  `json:"level"`
			Ongoing bool    `json:"ongoing"`
		} `json:"incidents"`
	}
	if json.Unmarshal(body, &r) != nil || r.Incidents == nil {
		return nil, false, false
	}
	for _, i := range r.Incidents {
		if !i.Ongoing {
			continue
		}
		a := glancesAlert{End: -1, State: i.Level, Type: i.Plugin, Detail: i.Field}
		if i.Key != nil && *i.Key != "" {
			a.Detail = strings.TrimSpace(*i.Key + " " + i.Field)
		}
		alerts = append(alerts, a)
	}
	return alerts, r.Initializing, true
}

func (glancesChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GlancesConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Password != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	api := "/api/5"
	code, body, err := get(api+"/alert/incidents", 2<<20)
	if err == nil && code == http.StatusNotFound {
		api = "/api/4"
		code, body, err = get(api+"/alert", 2<<20)
	}
	if err == nil && code == http.StatusNotFound {
		api = "/api/3"
		code, body, err = get(api+"/alert", 2<<20)
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Glances erişimi reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin", code))
	case code == http.StatusNotFound:
		return fail("Glances uyarı ucu bulunamadı (HTTP 404): adresi ve glances -w kipini denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Glances yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Glances yanıtı HTTP %d", code))
	}
	var alerts []glancesAlert
	var initializing, ok bool
	if api == "/api/5" {
		alerts, initializing, ok = glancesIncidents(body)
	} else {
		alerts, ok = glancesAlerts(body)
	}
	if !ok {
		return fail("Glances uyarı yanıtı okunamadı: adres Glances değil olabilir")
	}
	var filter []string
	if c.Types != "" {
		// v4 türleri büyük harf (MEM), v5 eklenti adları küçük (mem).
		filter = strings.Split(strings.ToLower(c.Types), ",")
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	var crits, warns []string
	seen := map[string]bool{}
	for _, a := range alerts {
		if a.End != -1 || !netbirdMatch(filter, strings.ToLower(a.Type)) {
			continue
		}
		st := strings.ToUpper(strings.TrimSpace(a.State))
		if st != "CRITICAL" && st != "WARNING" {
			continue
		}
		label := clip(a.Type, 40)
		if d := clip(a.Detail, 60); d != "" {
			label += " (" + d + ")"
		}
		if a.Max != 0 {
			label += fmt.Sprintf(" (%.1f)", a.Max)
		}
		if seen[st+label] {
			continue
		}
		seen[st+label] = true
		if st == "CRITICAL" {
			crits = append(crits, label)
		} else {
			warns = append(warns, label)
		}
	}
	list := func(xs []string) string {
		if len(xs) > 5 {
			return strings.Join(xs[:5], "; ") + fmt.Sprintf(" (+%d)", len(xs)-5)
		}
		return strings.Join(xs, "; ")
	}
	switch {
	case len(crits) > 0:
		return fail(fmt.Sprintf("Glances %d kritik uyarı: %s", len(crits), list(crits)))
	case len(warns) > 0 && c.WarnDown:
		return fail(fmt.Sprintf("Glances %d uyarı: %s", len(warns), list(warns)))
	}
	name := "Glances"
	if api == "/api/5" && initializing {
		return Result{Up: true, PingMs: ping, Message: "Glances yeni başladı: uyarılar henüz ölçülüyor"}
	}
	if api == "/api/3" {
		name += " v3"
	}
	if sc, sb, err := get(api+"/system", 256*1024); err == nil && sc == http.StatusOK {
		var s struct {
			Hostname string `json:"hostname"`
		}
		if json.Unmarshal(sb, &s) == nil {
			if h := clip(s.Hostname, 60); h != "" {
				name += " (" + h + ")"
			}
		}
	}
	if len(warns) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: kritik uyarı yok, %d uyarı: %s", name, len(warns), list(warns))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: süren uyarı yok", name)}
}
