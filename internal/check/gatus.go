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

// Gatus. GET /api/v1/endpoints/statuses?page=1&pageSize=1: her uç (endpoint ya da
// external-endpoint) için en yeni sonuç; success false olan uç sayısı max_failed'i aşarsa
// down, ilk uçlar "grup/ad: hata" biçiminde iletiye. groups süzgeci verilirse yalnız o
// gruplara bakılır (büyük/küçük harf duyarsız), hiç uç bulunamayan grup down. Sonucu
// olmayan (henüz denetlenmemiş) uç sayılmaz. İsteğe bağlı Basic (security.basic).

type GatusConfig struct {
	URL       string `json:"url"`                  // ör. http://10.0.0.5:8080
	Groups    string `json:"groups,omitempty"`     // virgülle ayrılmış grup adı
	MaxFailed int    `json:"max_failed,omitempty"` // izin verilen başarısız uç sayısı
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type gatusChecker struct{}

func init() { Register("gatus", gatusChecker{}) }

func (gatusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GatusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Gatus adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Gatus adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	groups := bsTubes(c.Groups)
	if len(groups) > 100 {
		return nil, invalid("En çok 100 grup girilebilir")
	}
	for _, g := range groups {
		if len(g) > 200 || strings.ContainsAny(g, "\r\n") {
			return nil, invalid("Gatus grup adı geçersiz")
		}
	}
	c.Groups = strings.Join(groups, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("En çok başarısız uç 0-10000 olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Gatus kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	if len(c.Password) > 4096 {
		return nil, invalid("Gatus parolası çok uzun")
	}
	return encode(c), nil
}

func (gatusChecker) Target(raw json.RawMessage) string {
	var c GatusConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type gatusEndpoint struct {
	Name    string `json:"name"`
	Group   string `json:"group"`
	Results []struct {
		Success   bool      `json:"success"`
		Errors    []string  `json:"errors"`
		Timestamp time.Time `json:"timestamp"`
		Status    int       `json:"status"`
		Conds     []struct {
			Condition string `json:"condition"`
			Success   bool   `json:"success"`
		} `json:"conditionResults"`
	} `json:"results"`
}

func gatusClip(s string, n int) string {
	s = strings.TrimSpace(strings.ReplaceAll(s, "\n", " "))
	if len([]rune(s)) > n {
		return string([]rune(s)[:n]) + "..."
	}
	return s
}

// gatusEval uç durum listesini değerlendirir (saf).
func gatusEval(c GatusConfig, eps []gatusEndpoint) (bool, string) {
	want := map[string]bool{}
	for _, g := range bsTubes(c.Groups) {
		want[strings.ToLower(g)] = false
	}
	var failed []string
	checked := 0
	for _, e := range eps {
		g := strings.ToLower(strings.TrimSpace(e.Group))
		if len(want) > 0 {
			if _, ok := want[g]; !ok {
				continue
			}
			want[g] = true
		}
		if len(e.Results) == 0 {
			continue
		}
		last := e.Results[0]
		for _, r := range e.Results[1:] {
			if r.Timestamp.After(last.Timestamp) {
				last = r
			}
		}
		checked++
		if last.Success {
			continue
		}
		name := e.Name
		if e.Group != "" {
			name = e.Group + "/" + e.Name
		}
		why := ""
		if len(last.Errors) > 0 {
			why = last.Errors[0]
		} else {
			for _, cr := range last.Conds {
				if !cr.Success {
					why = cr.Condition
					break
				}
			}
		}
		if why != "" {
			name += ": " + gatusClip(why, 80)
		}
		failed = append(failed, gatusClip(name, 160))
	}
	var missing []string
	for g, seen := range want {
		if !seen {
			missing = append(missing, g)
		}
	}
	sort.Strings(missing)
	if len(missing) > 0 {
		return false, fmt.Sprintf("Gatus'ta uç bulunamayan grup: %s", strings.Join(missing, ", "))
	}
	if checked == 0 {
		return false, "Gatus sonuç bildirmiyor: denetlenmiş uç yok"
	}
	if len(failed) > c.MaxFailed {
		list := failed
		if len(list) > 5 {
			list = list[:5]
		}
		more := ""
		if len(failed) > 5 {
			more = fmt.Sprintf(" (+%d)", len(failed)-5)
		}
		return false, fmt.Sprintf("Gatus'ta %d/%d uç başarısız: %s%s", len(failed), checked, strings.Join(list, "; "), more)
	}
	if len(failed) > 0 {
		return true, fmt.Sprintf("Gatus: %d/%d uç başarısız (sınır %d)", len(failed), checked, c.MaxFailed)
	}
	return true, fmt.Sprintf("Gatus sağlıklı: %d uç başarılı", checked)
}

func (gatusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GatusConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/endpoints/statuses?page=1&pageSize=1", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("Gatus kimliği reddetti (HTTP %d): kullanıcı adı ve parolayı denetleyin (OIDC desteklenmez)", code))
	case code == http.StatusNotFound:
		return fail("Gatus durum ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Gatus yönlendirdi (HTTP %d): adresi denetleyin (OIDC desteklenmez)", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Gatus yanıtı HTTP %d", code))
	}
	var eps []gatusEndpoint
	if json.Unmarshal(body, &eps) != nil {
		return fail("Gatus durum yanıtı okunamadı: adres Gatus değil olabilir")
	}
	ok, msg := gatusEval(c, eps)
	return Result{Up: ok, PingMs: ping, Message: msg}
}
