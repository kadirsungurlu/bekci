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

// Xen Orchestra izleyicisi. REST API (/rest/v0) "authenticationToken" çereziyle
// okunur (belirteç: xo-cli --createToken ya da kullanıcı ayarları). Ana
// makineler /rest/v0/hosts?fields=name_label,power_state; power_state Running
// olmayan sayısı max_down sınırını aşarsa down, ilk 5 ad iletide. hosts
// (virgülle, sonda * önek) ana makine süzgeci; vms verilirse yalnız bu adlara
// uyan VM'ler de aynı kuralla sayılır (VM'lerin tümü sayılmaz: kapalı VM
// olağandır). Uyan yoksa down. Yalnız okuma; yönlendirme izlenmez, belirteç
// iletiye girmez.

type XenOrchestraConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token,omitempty"`
	Hosts     string `json:"hosts,omitempty"`
	VMs       string `json:"vms,omitempty"`
	MaxDown   int    `json:"max_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type xenOrchestraChecker struct{}

func init() { Register("xenorchestra", xenOrchestraChecker{}) }

func (xenOrchestraChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c XenOrchestraConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/rest/v0")
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("Xen Orchestra adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Xen Orchestra adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "authenticationToken="))
	if c.Token == "" {
		return nil, invalid("Xen Orchestra belirteci gerekli")
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t;,\"") {
		return nil, invalid("Xen Orchestra belirteci geçersiz")
	}
	for _, f := range []*string{&c.Hosts, &c.VMs} {
		parts := argocdList(*f)
		if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
			return nil, invalid("Xen Orchestra süzgeci çok uzun")
		}
		*f = strings.Join(parts, ",")
	}
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("En çok kapalı makine 0-100000 olmalı")
	}
	return encode(c), nil
}

func (xenOrchestraChecker) Target(raw json.RawMessage) string {
	var c XenOrchestraConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type xoObject struct {
	Name  string `json:"name_label"`
	Power string `json:"power_state"`
}

// xoStatus yanıt kodunu değerlendirir; boş dize tamam demektir.
func xoStatus(code int) string {
	switch {
	case code == http.StatusOK:
		return ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Xen Orchestra belirteci reddedildi (HTTP %d)", code)
	case code == http.StatusNotFound:
		return "Xen Orchestra REST API'si bulunamadı (HTTP 404): adresi ve XO sürümünü denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Xen Orchestra yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("Xen Orchestra yanıtı HTTP %d", code)
}

// xoParse nesne listesini okur.
func xoParse(ctype string, body []byte) ([]xoObject, bool) {
	var list []xoObject
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &list) != nil || list == nil {
		return nil, false
	}
	return list, true
}

// xoBad süzgece uyan nesneleri sayar, Running olmayanların adlarını döner.
func xoBad(list []xoObject, filter string, label string) (int, []string) {
	var names []string
	if filter != "" {
		names = strings.Split(filter, ",")
	}
	total := 0
	var bad []string
	for _, o := range list {
		if names != nil && !netbirdMatch(names, o.Name) {
			continue
		}
		total++
		if !strings.EqualFold(o.Power, "Running") {
			n := truncate(o.Name, 60)
			if label != "" {
				n = label + " " + n
			}
			bad = append(bad, n)
		}
	}
	return total, bad
}

// xoVerdict ana makine ve (varsa) VM listelerini değerlendirir (saf).
func xoVerdict(c XenOrchestraConfig, hosts, vms []xoObject) (bool, string) {
	ht, bad := xoBad(hosts, c.Hosts, "")
	if ht == 0 && c.Hosts != "" {
		return false, "Xen Orchestra: süzgece uyan ana makine yok"
	}
	vt := 0
	if c.VMs != "" {
		var vbad []string
		vt, vbad = xoBad(vms, c.VMs, "VM")
		if vt == 0 {
			return false, "Xen Orchestra: süzgece uyan VM yok"
		}
		bad = append(bad, vbad...)
	}
	if len(bad) > c.MaxDown {
		list := bad
		if len(list) > 5 {
			list = list[:5]
		}
		return false, fmt.Sprintf("Xen Orchestra: %d makine çalışmıyor: %s", len(bad), strings.Join(list, ", "))
	}
	if c.VMs != "" {
		return true, fmt.Sprintf("Xen Orchestra çalışıyor: %d ana makine, %d VM, %d çalışmıyor", ht, vt, len(bad))
	}
	return true, fmt.Sprintf("Xen Orchestra çalışıyor: %d ana makine, %d çalışmıyor", ht, len(bad))
}

func (xenOrchestraChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c XenOrchestraConfig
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
	get := func(kind string) ([]xoObject, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/rest/v0/"+kind+"?fields=name_label,power_state", nil)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		req.AddCookie(&http.Cookie{Name: "authenticationToken", Value: c.Token})
		resp, err := client.Do(req)
		if err != nil {
			return nil, describeErr(ctx, err)
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
		if m := xoStatus(resp.StatusCode); m != "" {
			return nil, m
		}
		list, ok := xoParse(resp.Header.Get("Content-Type"), body)
		if !ok {
			return nil, "Xen Orchestra yanıtı okunamadı: adres Xen Orchestra REST API'si değil olabilir"
		}
		return list, ""
	}
	hosts, msg := get("hosts")
	if msg != "" {
		r := down(msg)
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	var vms []xoObject
	if c.VMs != "" {
		if vms, msg = get("vms"); msg != "" {
			r := down(msg)
			r.PingMs = ping
			return r
		}
	}
	up, m := xoVerdict(c, hosts, vms)
	return Result{Up: up, PingMs: ping, Message: m}
}
