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

// VMware vCenter Server (vSphere Automation REST API). Basic kimlikle POST /api/session bir oturum
// belirteci (JSON dize) döndürür; 7.0 U2 öncesi için POST /rest/com/vmware/cis/session ({"value":"..."}).
// Belirteç vmware-api-session-id başlığıyla gönderilir, denetim sonunda oturum DELETE ile kapatılır
// (vCenter oturum sınırı dolmasın). GET /api/vcenter/host: [{"host","name","connection_state","power_state"}];
// CONNECTED olmayan ana makine max_down (0) sınırını aşarsa çalışmıyor sayılır. hosts doluysa (sonda * önek)
// yalnız eşleşen adlar sayılır, hiçbiri eşleşmezse çalışmıyor. GET /api/appliance/health/system "green"
// | "yellow" | "orange" | "red" | "gray": orange/red çalışmıyor, yellow iletide (yellow_down ile çalışmıyor);
// okunamazsa (yetki) yalnız not düşülür. GET /api/appliance/system/version sürümü iletiye ekler.

type VCenterConfig struct {
	URL        string `json:"url"` // ör. https://vcenter.example.com
	Username   string `json:"username"`
	Password   string `json:"password,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
	MaxDown    int    `json:"max_down"`
	YellowDown bool   `json:"yellow_down"`
	Hosts      string `json:"hosts,omitempty"` // virgülle: esx01.example.com,esx-prod*
}

type vcenterChecker struct{}

func init() { Register("vcenter", vcenterChecker{}) }

func (vcenterChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VCenterConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/api", "/rest", "/ui"} {
		c.URL = strings.TrimSuffix(c.URL, s)
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("vCenter adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("vCenter adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.Username == "" {
		return nil, invalid("vCenter kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, ": \t") || len(c.Username) > 256 {
		return nil, invalid("vCenter kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.MaxDown < 0 || c.MaxDown > 10000 {
		return nil, invalid("vCenter kapalı ana makine sınırı 0-10000 olmalı")
	}
	var names []string
	for _, p := range strings.Split(c.Hosts, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) > 255 || strings.ContainsAny(p, " \t") || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("vCenter ana makine adı geçersiz: %s", p)
		}
		names = append(names, p)
	}
	if len(names) > 100 {
		return nil, invalid("vCenter ana makine listesi en çok 100 ad")
	}
	c.Hosts = strings.Join(names, ",")
	return encode(c), nil
}

func (vcenterChecker) Target(raw json.RawMessage) string {
	var c VCenterConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (vcenterChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VCenterConfig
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
	token := ""
	do := func(ctx context.Context, method, path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if token == "" {
			req.SetBasicAuth(c.Username, c.Password)
		} else {
			req.Header.Set("vmware-api-session-id", token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	clip := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > 60 {
			s = s[:60] + "..."
		}
		return s
	}
	start := time.Now()
	legacy := false
	code, body, err := do(ctx, http.MethodPost, "/api/session")
	if err == nil && code == http.StatusNotFound {
		legacy = true
		code, body, err = do(ctx, http.MethodPost, "/rest/com/vmware/cis/session")
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized:
		return fail("vCenter kimliği reddetti (HTTP 401): kullanıcı adı (ör. izle@vsphere.local) ve parolayı denetleyin")
	case code == http.StatusForbidden:
		return fail("vCenter erişimi reddetti (HTTP 403)")
	case code == http.StatusNotFound:
		return fail("vCenter REST ucu bulunamadı (HTTP 404): adres vCenter Server olmalı (ESXi doğrudan desteklenmez)")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("vCenter yönlendirdi (HTTP %d): adresi https:// ile girin", code))
	case code != http.StatusOK && code != http.StatusCreated:
		return fail(fmt.Sprintf("vCenter oturum yanıtı HTTP %d", code))
	}
	// unwrap eski /rest yanıtlarındaki {"value": ...} zarfını açar.
	unwrap := func(b []byte, v any) error {
		if legacy {
			var w struct {
				Value json.RawMessage `json:"value"`
			}
			if err := json.Unmarshal(b, &w); err != nil {
				return err
			}
			b = w.Value
		}
		return json.Unmarshal(b, v)
	}
	if unwrap(body, &token) != nil || token == "" {
		return fail("vCenter oturum yanıtı okunamadı: adres vCenter REST API değil olabilir")
	}
	defer func() {
		dctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
		defer cancel()
		if legacy {
			do(dctx, http.MethodDelete, "/rest/com/vmware/cis/session")
		} else {
			do(dctx, http.MethodDelete, "/api/session")
		}
	}()
	prefix := "/api"
	if legacy {
		prefix = "/rest"
	}
	hcode, hbody, err := do(ctx, http.MethodGet, prefix+"/vcenter/host")
	if err != nil {
		return fail(fmt.Sprintf("vCenter ana makine listesi alınamadı: %s", describeErr(ctx, err)))
	}
	if hcode == http.StatusForbidden || hcode == http.StatusUnauthorized {
		return fail(fmt.Sprintf("vCenter ana makine listesi için yetki yok (HTTP %d): kullanıcıya en az salt okunur rol verin", hcode))
	}
	if hcode != http.StatusOK {
		return fail(fmt.Sprintf("vCenter ana makine listesi HTTP %d", hcode))
	}
	var hosts []struct {
		Name  string `json:"name"`
		State string `json:"connection_state"`
	}
	if unwrap(hbody, &hosts) != nil {
		return fail("vCenter ana makine listesi okunamadı")
	}
	var pats []string
	if c.Hosts != "" {
		pats = strings.Split(c.Hosts, ",")
	}
	match := func(name string) bool {
		if len(pats) == 0 {
			return true
		}
		for _, p := range pats {
			if pre, ok := strings.CutSuffix(p, "*"); ok {
				if strings.HasPrefix(strings.ToLower(name), strings.ToLower(pre)) {
					return true
				}
			} else if strings.EqualFold(name, p) {
				return true
			}
		}
		return false
	}
	var bad []string
	total := 0
	for _, h := range hosts {
		if !match(h.Name) {
			continue
		}
		total++
		if !strings.EqualFold(h.State, "CONNECTED") {
			bad = append(bad, fmt.Sprintf("%s (%s)", clip(h.Name), strings.ToLower(clip(h.State))))
		}
	}
	var problems []string
	if len(pats) > 0 && total == 0 {
		problems = append(problems, "süzgece uyan ana makine yok")
	}
	if len(bad) > c.MaxDown {
		list := bad
		extra := ""
		if len(list) > 5 {
			extra = fmt.Sprintf(" ve %d ana makine daha", len(list)-5)
			list = list[:5]
		}
		problems = append(problems, fmt.Sprintf("%d/%d ana makine bağlı değil: %s%s", len(bad), total, strings.Join(list, ", "), extra))
	}
	healthNote := ""
	scode, sbody, err := do(ctx, http.MethodGet, prefix+"/appliance/health/system")
	var health string
	if err == nil && scode == http.StatusOK && unwrap(sbody, &health) == nil && health != "" {
		switch strings.ToLower(health) {
		case "green":
			healthNote = ", uygulama sağlığı green"
		case "orange", "red":
			problems = append(problems, fmt.Sprintf("uygulama sağlığı %s", strings.ToLower(clip(health))))
		case "yellow":
			if c.YellowDown {
				problems = append(problems, "uygulama sağlığı yellow")
			} else {
				healthNote = ", uygulama sağlığı yellow (uyarı)"
			}
		default:
			healthNote = fmt.Sprintf(", uygulama sağlığı %s", strings.ToLower(clip(health)))
		}
	} else if err == nil {
		healthNote = fmt.Sprintf(", uygulama sağlığı okunamadı (HTTP %d)", scode)
	}
	name := "vCenter"
	vcode, vbody, err := do(ctx, http.MethodGet, prefix+"/appliance/system/version")
	if err == nil && vcode == http.StatusOK {
		var v struct {
			Version string `json:"version"`
			Build   string `json:"build"`
		}
		if unwrap(vbody, &v) == nil && clip(v.Version) != "" {
			name += " " + clip(v.Version)
		}
	}
	if len(problems) > 0 {
		return fail(fmt.Sprintf("%s sorunlu: %s", name, strings.Join(problems, "; ")))
	}
	downNote := ""
	if len(bad) > 0 {
		downNote = fmt.Sprintf(", bağlı olmayan %d (sınır %d)", len(bad), c.MaxDown)
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s çalışıyor: %d ana makine%s%s", name, total, downNote, healthNote)}
}
