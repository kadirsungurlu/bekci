package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// DirectAdmin izleyicisi. Eski (legacy) API'ye GET /CMD_API_SHOW_SERVICES
// (json=yes) ile servis listesi sorulur; Basic kimlik: yönetici kullanıcı adı +
// giriş anahtarı (Login Key, önerilen) ya da parola. Yanıt sürüme göre JSON
// nesnesi ya da URL kodlu "ad=DURUM&..." olabilir: ikisi de okunur. Durum
// ON/running/active dışı olan servis down; ilk 5 adı iletide. Servis süzgeci
// verilirse yalnız onlara bakılır, bulunamayan da down. "error=1&text=..."
// biçimli hata iletisi gösterilir. Yalnız okunur; yönlendirme izlenmez.

type DirectAdminConfig struct {
	URL       string `json:"url"`
	Username  string `json:"username"`
	Password  string `json:"password"`
	Services  string `json:"services"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type directAdminChecker struct{}

func init() { Register("directadmin", directAdminChecker{}) }

func directAdminUserOK(s string) bool {
	if s == "" || len(s) > 64 {
		return false
	}
	for _, r := range s {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' || r == '-' || r == '_' || r == '.') {
			return false
		}
	}
	return true
}

func (directAdminChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DirectAdminConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("DirectAdmin adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("DirectAdmin adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	p := strings.TrimRight(u.Path, "/")
	if i := strings.LastIndex(strings.ToUpper(p), "/CMD_"); i >= 0 {
		p = p[:i]
	}
	u.Path, u.RawPath = p, ""
	c.URL = u.String()
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" || c.Password == "" {
		return nil, invalid("DirectAdmin kullanıcı adı ve giriş anahtarı gerekli")
	}
	if !directAdminUserOK(c.Username) || len(c.Password) > 200 || strings.ContainsAny(c.Password, "\r\n\x00") {
		return nil, invalid("DirectAdmin kimliği geçersiz")
	}
	var parts []string
	for _, s := range strings.Split(c.Services, ",") {
		if s = strings.TrimSpace(s); s != "" {
			parts = append(parts, s)
		}
	}
	if len(parts) > 50 || len(strings.Join(parts, ",")) > 1000 {
		return nil, invalid("DirectAdmin servis süzgeci çok uzun")
	}
	c.Services = strings.Join(parts, ",")
	return encode(c), nil
}

func (directAdminChecker) Target(raw json.RawMessage) string {
	var c DirectAdminConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// directAdminRunning servis durum metninin çalışıyor anlamına gelip gelmediği.
func directAdminRunning(s string) bool {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "on", "running", "active", "1", "true", "yes", "up":
		return true
	}
	return false
}

// directAdminParse yanıt gövdesinden servis -> durum tablosu çıkarır (saf).
// İkinci dönüş "error=1" ise hata metnidir.
func directAdminParse(body string) (map[string]string, string, bool) {
	b := strings.TrimSpace(body)
	if strings.HasPrefix(b, "{") {
		var m map[string]json.RawMessage
		if json.Unmarshal([]byte(b), &m) != nil {
			return nil, "", false
		}
		if e, ok := m["error"]; ok {
			var es string
			if json.Unmarshal(e, &es) != nil {
				es = strings.Trim(string(e), `"`)
			}
			if es != "" && es != "0" {
				var txt, det string
				json.Unmarshal(m["result"], &det)
				json.Unmarshal(m["text"], &txt)
				if det != "" {
					txt = strings.TrimSpace(txt + " " + det)
				}
				if txt == "" {
					txt = "error=" + es
				}
				return nil, truncate(txt, 150), true
			}
		}
		out := map[string]string{}
		for k, v := range m {
			var s string
			if json.Unmarshal(v, &s) == nil {
				out[k] = s
				continue
			}
			// {"httpd":{"status":"running"}} biçimi
			var o map[string]any
			if json.Unmarshal(v, &o) == nil {
				for _, key := range []string{"status", "state", "running"} {
					if x, ok := o[key]; ok {
						out[k] = fmt.Sprint(x)
						break
					}
				}
			}
		}
		return out, "", true
	}
	if strings.ContainsAny(b, "<\n") || !strings.Contains(b, "=") {
		return nil, "", false
	}
	q, err := url.ParseQuery(b)
	if err != nil {
		return nil, "", false
	}
	if q.Get("error") != "" && q.Get("error") != "0" {
		txt := strings.TrimSpace(q.Get("text") + " " + q.Get("details"))
		if txt == "" {
			txt = "error=" + q.Get("error")
		}
		return nil, truncate(txt, 150), true
	}
	out := map[string]string{}
	for k, v := range q {
		if len(v) > 0 {
			out[k] = v[0]
		}
	}
	return out, "", true
}

// directAdminVerdict servis tablosunu değerlendirir (saf).
func directAdminVerdict(svcs map[string]string, filter string) (bool, string) {
	var down, missing []string
	checked := 0
	if filter == "" {
		names := make([]string, 0, len(svcs))
		for n := range svcs {
			names = append(names, n)
		}
		sort.Strings(names)
		for _, n := range names {
			checked++
			if !directAdminRunning(svcs[n]) {
				down = append(down, n)
			}
		}
	} else {
		by := map[string]string{}
		for n := range svcs {
			by[strings.ToLower(n)] = n
		}
		for _, f := range strings.Split(filter, ",") {
			n, ok := by[strings.ToLower(f)]
			if !ok {
				missing = append(missing, f)
				continue
			}
			checked++
			if !directAdminRunning(svcs[n]) {
				down = append(down, n)
			}
		}
	}
	first := func(s []string) string {
		if len(s) > 5 {
			return strings.Join(s[:5], ", ") + ", ..."
		}
		return strings.Join(s, ", ")
	}
	if len(down) > 0 {
		return false, fmt.Sprintf("DirectAdmin: %d servis çalışmıyor: %s", len(down), first(down))
	}
	if len(missing) > 0 {
		return false, fmt.Sprintf("DirectAdmin: servis bulunamadı: %s", first(missing))
	}
	if checked == 0 {
		return false, "DirectAdmin servis listesi boş"
	}
	return true, fmt.Sprintf("DirectAdmin: %d servis çalışıyor", checked)
}

func directAdminStatus(code int, loc string) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("DirectAdmin kimliği reddedildi (HTTP %d): kullanıcı adı ve giriş anahtarını denetleyin", code)
	case code >= 300 && code < 400:
		if loc != "" {
			return fmt.Sprintf("DirectAdmin yönlendirdi (HTTP %d -> %s): adresi denetleyin (genelde https://<sunucu>:2222)", code, truncate(loc, 100))
		}
		return fmt.Sprintf("DirectAdmin yönlendirdi (HTTP %d): adresi denetleyin (genelde https://<sunucu>:2222)", code)
	}
	return fmt.Sprintf("DirectAdmin yanıtı HTTP %d", code)
}

func (directAdminChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DirectAdminConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/CMD_API_SHOW_SERVICES?json=yes", nil)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	req.SetBasicAuth(c.Username, c.Password)
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return res(false, describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return res(false, directAdminStatus(resp.StatusCode, resp.Header.Get("Location")))
	}
	svcs, errText, ok := directAdminParse(string(b))
	if !ok {
		return res(false, "DirectAdmin API yanıtı okunamadı: adres bir DirectAdmin sunucusu değil ya da kullanıcı yönetici değil")
	}
	if errText != "" {
		return res(false, fmt.Sprintf("DirectAdmin API hata verdi: %s", errText))
	}
	up, msg := directAdminVerdict(svcs, c.Services)
	return res(up, msg)
}
