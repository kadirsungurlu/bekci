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

// AWX / Ansible Automation Platform (denetleyici) izleyicisi. Önce
// /api/v2/ping/ okunur (AAP 2.5 ağ geçidinde /api/controller/v2/ping/);
// kapasitesi 0 olan örnek (instance) varsa down, adları iletide. Sonra son
// window_min dakikada bitmiş, durumu failed ya da error olan işler
// /jobs/?status__in=failed,error&finished__gt=... ile sayılır; sayı
// max_failed sınırını aşarsa down, ilk 5 iş adı iletide. jobs (virgülle,
// sonda * önek) süzgeci iş adına uygulanır. Kimlik: token (Bearer, OAuth2 ya
// da kişisel erişim belirteci) ya da kullanıcı adı + parola (Basic).
// Yönlendirme izlenmez.

type AWXConfig struct {
	URL       string `json:"url"` // ör. https://awx.ornek.com
	Token     string `json:"token,omitempty"`
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	WindowMin int    `json:"window_min"`
	MaxFailed int    `json:"max_failed"`
	Jobs      string `json:"jobs,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type awxChecker struct{}

func init() { Register("awx", awxChecker{}) }

func (awxChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AWXConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/v2", "/controller", "/api", "/#"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("AWX adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("AWX adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	c.Username = strings.TrimSpace(c.Username)
	if c.Token == "" && c.Username == "" {
		return nil, invalid("AWX belirteci ya da kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Token, " \t\r\n") || len(c.Token) > 4096 {
		return nil, invalid("AWX belirteci boşluk içermemeli")
	}
	if strings.ContainsAny(c.Username, ": \t\r\n") || len(c.Username) > 256 {
		return nil, invalid("AWX kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.WindowMin == 0 {
		c.WindowMin = 60
	}
	if c.WindowMin < 5 || c.WindowMin > 10080 {
		return nil, invalid("AWX iş penceresi 5-10080 dakika olmalı")
	}
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("AWX başarısız iş sınırı 0-10000 olmalı")
	}
	parts := argocdList(c.Jobs)
	for _, p := range parts {
		if len(p) > 512 || strings.Contains(strings.TrimSuffix(p, "*"), "*") {
			return nil, invalid("AWX iş adı geçersiz: %s", p)
		}
	}
	if len(parts) > 100 {
		return nil, invalid("AWX iş listesi en çok 100 ad")
	}
	c.Jobs = strings.Join(parts, ",")
	return encode(c), nil
}

func (awxChecker) Target(raw json.RawMessage) string {
	var c AWXConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type awxPing struct {
	Version   string `json:"version"`
	Instances []struct {
		Node     string `json:"node"`
		NodeType string `json:"node_type"`
		Capacity *int   `json:"capacity"`
	} `json:"instances"`
}

type awxJob struct {
	ID     int    `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status"`
}

// awxInstances kapasitesi 0 olan örnekleri döndürür (saf). Yürütme (hop)
// düğümlerinin kapasitesi hep 0'dır, sayılmaz.
func awxInstances(p awxPing) (int, []string) {
	var bad []string
	total := 0
	for _, in := range p.Instances {
		if strings.EqualFold(in.NodeType, "hop") {
			continue
		}
		total++
		if in.Capacity != nil && *in.Capacity <= 0 {
			bad = append(bad, truncate(in.Node, 60))
		}
	}
	return total, bad
}

// awxJobsVerdict başarısız işleri değerlendirir (saf). count süzgeçsizken
// API'nin verdiği toplamdır.
func awxJobsVerdict(c AWXConfig, count int, jobs []awxJob) (int, []string) {
	var names []string
	if c.Jobs != "" {
		names = strings.Split(c.Jobs, ",")
	}
	var bad []string
	n := 0
	for _, j := range jobs {
		if names != nil && !netbirdMatch(names, j.Name) {
			continue
		}
		n++
		bad = append(bad, fmt.Sprintf("%s #%d", truncate(j.Name, 60), j.ID))
	}
	if names == nil && count > n {
		n = count
	}
	return n, bad
}

func (awxChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AWXConfig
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
	get := func(path string, limit int64) (int, string, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, "", nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		} else {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, "", nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, resp.Header.Get("Content-Type"), body, nil
	}
	start := time.Now()
	prefix := "/api/v2"
	code, ctype, body, err := get(prefix+"/ping/", 1<<20)
	if err == nil && code == http.StatusNotFound {
		prefix = "/api/controller/v2"
		code, ctype, body, err = get(prefix+"/ping/", 1<<20)
	}
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	status := func(code int) (string, bool) {
		switch {
		case code == http.StatusUnauthorized:
			return "AWX kimliği reddetti (HTTP 401): belirteci ya da kullanıcı adı ve parolayı denetleyin", false
		case code == http.StatusForbidden:
			return "AWX erişimi reddetti (HTTP 403): kullanıcıya işleri görme izni verin", false
		case code == http.StatusNotFound:
			return "AWX API ucu bulunamadı (HTTP 404): adresi denetleyin", false
		case code >= 300 && code < 400:
			return fmt.Sprintf("AWX yönlendirdi (HTTP %d): adresi denetleyin", code), false
		case code != http.StatusOK:
			return fmt.Sprintf("AWX yanıtı HTTP %d", code), false
		}
		return "", true
	}
	if m, ok := status(code); !ok {
		return fail(m)
	}
	var p awxPing
	if !strings.Contains(strings.ToLower(ctype), "json") || json.Unmarshal(body, &p) != nil || (p.Version == "" && p.Instances == nil) {
		return fail("AWX yanıtı okunamadı: adres AWX / Ansible Automation Platform API'si değil olabilir")
	}
	total, zero := awxInstances(p)
	if len(zero) > 0 {
		return fail(fmt.Sprintf("AWX: %d/%d örneğin kapasitesi 0: %s", len(zero), total, strings.Join(zero[:min(len(zero), 5)], ", ")))
	}
	since := time.Now().UTC().Add(-time.Duration(c.WindowMin) * time.Minute).Format(time.RFC3339)
	q := url.Values{}
	q.Set("status__in", "failed,error")
	q.Set("finished__gt", since)
	q.Set("order_by", "-finished")
	q.Set("page_size", "200")
	jc, jt, jb, err := get(prefix+"/jobs/?"+q.Encode(), 8<<20)
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if m, ok := status(jc); !ok {
		return fail(m)
	}
	var jr struct {
		Count   *int     `json:"count"`
		Results []awxJob `json:"results"`
	}
	if !strings.Contains(strings.ToLower(jt), "json") || json.Unmarshal(jb, &jr) != nil || jr.Count == nil {
		return fail("AWX iş listesi okunamadı")
	}
	n, bad := awxJobsVerdict(c, *jr.Count, jr.Results)
	if n > c.MaxFailed {
		if len(bad) > 5 {
			bad = bad[:5]
		}
		if n > len(bad) {
			return fail(fmt.Sprintf("AWX: son %d dk: %d iş başarısız: %s ve %d iş daha", c.WindowMin, n, strings.Join(bad, ", "), n-len(bad)))
		}
		return fail(fmt.Sprintf("AWX: son %d dk: %d iş başarısız: %s", c.WindowMin, n, strings.Join(bad, ", ")))
	}
	msg := fmt.Sprintf("AWX çalışıyor: %d örnek", total)
	if n > 0 {
		msg += "; " + fmt.Sprintf("son %d dk: başarısız %d iş (sınır %d)", c.WindowMin, n, c.MaxFailed)
	}
	if v := strings.TrimSpace(p.Version); v != "" && len(v) <= 60 && !strings.ContainsAny(v, "<>{}\r\n\t") {
		msg += "; " + fmt.Sprintf("AWX sürümü %s", v)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
