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

// Netdata ajanı. GET /api/v1/alarms (varsayılan: yalnız tetiklenmiş uyarılar):
// {"hostname":"web1","status":true,"alarms":{"system.cpu.10min_cpu_usage":{"name":"10min_cpu_usage",
// "chart":"system.cpu","status":"WARNING","value_string":"92%","silenced":false,...}}}.
// CRITICAL uyarı çalışmıyor sayılır; WARNING iletiye yazılır, warn_down açıksa çalışmıyor.
// Susturulmuş (silenced) uyarılar sayılmaz. Ad süzgeci: virgülle uyarı adı, grafik ya da
// grafik.ad; sonda * önek. Bearer koruması açıksa belirteç gönderilir. Sağlıklıyken
// GET /api/v1/info sürümü iletiye eklenir. Yönlendirme izlenmez.

type NetdataConfig struct {
	URL       string `json:"url"` // ör. http://sunucu:19999
	Token     string `json:"token,omitempty"`
	Names     string `json:"names,omitempty"` // virgülle uyarı adı/grafik, sonda * önek
	WarnDown  bool   `json:"warn_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type netdataChecker struct{}

func init() { Register("netdata", netdataChecker{}) }

func (netdataChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NetdataConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/api/v1")
	if c.URL == "" {
		return nil, invalid("Netdata adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Netdata adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("Netdata belirteci geçersiz")
	}
	var parts []string
	for _, p := range strings.Split(c.Names, ",") {
		if p = strings.TrimSpace(p); p != "" {
			parts = append(parts, p)
		}
	}
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("Netdata uyarı süzgeci çok uzun")
	}
	c.Names = strings.Join(parts, ",")
	return encode(c), nil
}

func (netdataChecker) Target(raw json.RawMessage) string {
	var c NetdataConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (netdataChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c NetdataConfig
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
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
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
	code, body, err := get("/api/v1/alarms", 4<<20)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Netdata erişimi reddetti (HTTP %d): belirteci denetleyin", code))
	case code == http.StatusNotFound:
		return fail("Netdata uyarı ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Netdata yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Netdata yanıtı HTTP %d", code))
	}
	type alarm struct {
		Name     string `json:"name"`
		Chart    string `json:"chart"`
		Status   string `json:"status"`
		Value    string `json:"value_string"`
		Silenced bool   `json:"silenced"`
	}
	var st struct {
		Hostname string           `json:"hostname"`
		Alarms   map[string]alarm `json:"alarms"`
	}
	if json.Unmarshal(body, &st) != nil || st.Alarms == nil {
		return fail("Netdata uyarı yanıtı okunamadı: adres Netdata değil olabilir")
	}
	var filter []string
	if c.Names != "" {
		filter = strings.Split(c.Names, ",")
	}
	clip := func(s string, n int) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > n {
			s = s[:n] + "..."
		}
		return s
	}
	keys := make([]string, 0, len(st.Alarms))
	for k := range st.Alarms {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	var crits, warns []string
	for _, k := range keys {
		a := st.Alarms[k]
		if a.Silenced {
			continue
		}
		if len(filter) > 0 && !netbirdMatch(filter, a.Name) && !netbirdMatch(filter, a.Chart) && !netbirdMatch(filter, k) {
			continue
		}
		label := clip(a.Chart+"."+a.Name, 60)
		if a.Name == "" {
			label = clip(k, 60)
		}
		if v := clip(a.Value, 20); v != "" {
			label += " (" + v + ")"
		}
		switch strings.ToUpper(strings.TrimSpace(a.Status)) {
		case "CRITICAL":
			crits = append(crits, label)
		case "WARNING":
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
		return fail(fmt.Sprintf("Netdata %d kritik uyarı: %s", len(crits), list(crits)))
	case len(warns) > 0 && c.WarnDown:
		return fail(fmt.Sprintf("Netdata %d uyarı: %s", len(warns), list(warns)))
	}
	ver := ""
	if vc, vb, err := get("/api/v1/info", 256*1024); err == nil && vc == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(vb, &v) == nil {
			ver = clip(v.Version, 40)
		}
	}
	name := "Netdata"
	if ver != "" {
		name += " " + ver
	}
	if h := clip(st.Hostname, 60); h != "" {
		name += " (" + h + ")"
	}
	if len(warns) > 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: kritik uyarı yok, %d uyarı: %s", name, len(warns), list(warns))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: tetiklenmiş uyarı yok", name)}
}
