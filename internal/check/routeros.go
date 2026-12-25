package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// MikroTik RouterOS v7 REST API (www-ssl ya da www hizmeti, /rest). Basic kimlik zorunlu
// (salt okunur "read" grubundaki kullanıcı yeterli). GET /rest/system/resource:
// {"cpu-load":"3","free-memory":"...","total-memory":"...","uptime":"1w2d","version":"7.14.3 (stable)",
// "board-name":"RB5009"}; RouterOS değerleri dize olarak verir, sayı da kabul edilir.
// cpu-load > max_cpu (0 kapalı) ya da boş bellek yüzdesi < min_free_mem_pct (0 kapalı) çalışmıyor sayılır.
// interfaces doluysa GET /rest/interface okunur; listedeki (sonda * önek) etkin arayüzlerden
// running false olan ya da hiç bulunamayan ad çalışmıyor sayılır; devre dışı arayüz sayılmaz.

type RouterOSConfig struct {
	URL           string `json:"url"` // ör. https://192.168.88.1
	Username      string `json:"username"`
	Password      string `json:"password,omitempty"`
	IgnoreTLS     bool   `json:"ignore_tls"`
	MaxCPU        int    `json:"max_cpu"`
	MinFreeMemPct int    `json:"min_free_mem_pct"`
	Interfaces    string `json:"interfaces,omitempty"` // virgülle: ether1,sfp*
}

type routerosChecker struct{}

func init() { Register("routeros", routerosChecker{}) }

func (routerosChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	c := RouterOSConfig{MaxCPU: 90, MinFreeMemPct: 10}
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL, _, _ = strings.Cut(strings.TrimSpace(c.URL), "#")
	c.URL = strings.TrimRight(c.URL, "/")
	c.URL = strings.TrimSuffix(c.URL, "/webfig") // yapıştırılan yönetim sayfası (/webfig/#Interfaces)
	c.URL = strings.TrimSuffix(c.URL, "/rest")
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("RouterOS adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("RouterOS adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.Username == "" {
		return nil, invalid("RouterOS kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username, ": \t") || len(c.Username) > 256 {
		return nil, invalid("RouterOS kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.MaxCPU < 0 || c.MaxCPU > 100 {
		return nil, invalid("RouterOS işlemci sınırı 0-100 olmalı")
	}
	if c.MinFreeMemPct < 0 || c.MinFreeMemPct > 100 {
		return nil, invalid("RouterOS boş bellek sınırı 0-100 olmalı")
	}
	var names []string
	for _, p := range strings.Split(c.Interfaces, ",") {
		p = strings.TrimSpace(p)
		if p == "" {
			continue
		}
		if len(p) > 64 || strings.ContainsAny(p, "\t\r\n") || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("RouterOS arayüz adı geçersiz: %s", p)
		}
		names = append(names, p)
	}
	if len(names) > 50 {
		return nil, invalid("RouterOS arayüz listesi en çok 50 ad")
	}
	c.Interfaces = strings.Join(names, ",")
	return encode(c), nil
}

func (routerosChecker) Target(raw json.RawMessage) string {
	var c RouterOSConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// rosNum RouterOS değerini (dize ya da sayı) sayıya çevirir.
type rosNum struct {
	V  float64
	OK bool
}

func (n *rosNum) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if f, err := strconv.ParseFloat(strings.TrimSpace(s), 64); err == nil {
		n.V, n.OK = f, true
	}
	return nil
}

// rosBool "true"/"false" dize ya da JSON bool.
type rosBool bool

func (b *rosBool) UnmarshalJSON(raw []byte) error {
	*b = rosBool(strings.EqualFold(strings.Trim(string(raw), `"`), "true"))
	return nil
}

func (routerosChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RouterOSConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.SetBasicAuth(c.Username, c.Password)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, body, nil
	}
	clip := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		if r := []rune(s); len(r) > 60 {
			s = string(r[:60]) + "..."
		}
		return s
	}
	start := time.Now()
	code, body, err := get("/rest/system/resource")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		msg := describeErr(ctx, err)
		if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
			msg = "RouterOS bu bağlantı noktasında HTTPS konuşmuyor: adresi http:// yapın ya da www-ssl bağlantı noktasını girin"
		}
		r := down(msg)
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized:
		return fail("RouterOS kimliği reddetti (HTTP 401): kullanıcı adını, parolayı ve grubun rest-api iznini denetleyin")
	case code == http.StatusForbidden:
		return fail("RouterOS erişimi reddetti (HTTP 403): kullanıcının grubunda read ve rest-api izni olmalı")
	case code == http.StatusNotFound:
		return fail("RouterOS REST ucu bulunamadı (HTTP 404): RouterOS v7 ve www/www-ssl hizmeti gerekli")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("RouterOS yönlendirdi (HTTP %d): adresi denetleyin (REST için www-ssl önerilir)", code))
	case code == http.StatusInternalServerError && strings.Contains(string(body), "not allowed"):
		// read izni olmayan grup: 500 "std failure: not allowed (9)"
		return fail("RouterOS okumaya izin vermedi (HTTP 500, not allowed): kullanıcının grubunda read izni olmalı")
	case code != http.StatusOK:
		return fail(fmt.Sprintf("RouterOS yanıtı HTTP %d", code))
	}
	var res struct {
		CPU      rosNum `json:"cpu-load"`
		FreeMem  rosNum `json:"free-memory"`
		TotalMem rosNum `json:"total-memory"`
		Uptime   string `json:"uptime"`
		Version  string `json:"version"`
		Board    string `json:"board-name"`
	}
	if json.Unmarshal(body, &res) != nil || !res.CPU.OK {
		return fail("RouterOS kaynak yanıtı okunamadı: adres RouterOS REST API değil olabilir")
	}
	var problems []string
	if c.MaxCPU > 0 && res.CPU.V > float64(c.MaxCPU) {
		problems = append(problems, fmt.Sprintf("işlemci %%%.0f, sınır %%%d", res.CPU.V, c.MaxCPU))
	}
	memNote := ""
	if res.FreeMem.OK && res.TotalMem.OK && res.TotalMem.V > 0 {
		free := res.FreeMem.V * 100 / res.TotalMem.V
		memNote = fmt.Sprintf(", boş bellek %%%.0f", free)
		if c.MinFreeMemPct > 0 && free < float64(c.MinFreeMemPct) {
			problems = append(problems, fmt.Sprintf("boş bellek %%%.0f, sınır %%%d", free, c.MinFreeMemPct))
		}
	}
	ifNote := ""
	if c.Interfaces != "" {
		icode, ibody, err := get("/rest/interface?.proplist=name,running,disabled")
		if err != nil {
			return fail(fmt.Sprintf("RouterOS arayüz listesi alınamadı: %s", describeErr(ctx, err)))
		}
		if icode != http.StatusOK {
			return fail(fmt.Sprintf("RouterOS arayüz listesi HTTP %d", icode))
		}
		var ifs []struct {
			Name     string  `json:"name"`
			Running  rosBool `json:"running"`
			Disabled rosBool `json:"disabled"`
		}
		if json.Unmarshal(ibody, &ifs) != nil {
			return fail("RouterOS arayüz listesi okunamadı")
		}
		var downIf []string
		checked, disabled := 0, 0
		for _, pat := range strings.Split(c.Interfaces, ",") {
			prefix := strings.HasSuffix(pat, "*")
			p := strings.TrimSuffix(pat, "*")
			found := false
			for _, it := range ifs {
				if !(it.Name == p || (prefix && strings.HasPrefix(it.Name, p))) {
					continue
				}
				found = true
				if it.Disabled {
					disabled++
					continue
				}
				checked++
				if !it.Running {
					downIf = append(downIf, clip(it.Name))
				}
			}
			if !found {
				downIf = append(downIf, fmt.Sprintf("%s (bulunamadı)", clip(pat)))
			}
		}
		if len(downIf) > 0 {
			extra := ""
			if len(downIf) > 5 {
				extra = fmt.Sprintf(" ve %d arayüz daha", len(downIf)-5)
				downIf = downIf[:5]
			}
			problems = append(problems, fmt.Sprintf("çalışmayan arayüz: %s%s", strings.Join(downIf, ", "), extra))
		} else {
			ifNote = fmt.Sprintf(", %d arayüz çalışıyor", checked)
			if disabled > 0 {
				ifNote += fmt.Sprintf(", %d arayüz devre dışı", disabled)
			}
		}
	}
	name := "RouterOS"
	if v := clip(res.Version); v != "" {
		name += " " + v
	}
	if b := clip(res.Board); b != "" {
		name += " (" + b + ")"
	}
	if len(problems) > 0 {
		return fail(fmt.Sprintf("%s sorunlu: %s", name, strings.Join(problems, "; ")))
	}
	up := ""
	if u := clip(res.Uptime); u != "" {
		up = fmt.Sprintf(", açık kalma %s", u)
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s çalışıyor: işlemci %%%.0f%s%s%s", name, res.CPU.V, memNote, ifNote, up)}
}
