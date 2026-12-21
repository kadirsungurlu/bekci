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

// InfluxDB izleyicisi. Önce /health okunur (v1.8+, v2, v3): JSON status pass
// değilse down, iletisi yazılır; v3'ün düz "OK" yanıtı da kabul edilir. /health
// 404 dönerse v1 /ping (204 + X-Influxdb-Version) denenir. Belirteç verilirse
// "Authorization: Token" ile gönderilir ve v2 /api/v2/tasks okunur: etkin
// görevlerden lastRunStatus failed olanların sayısı max_failed sınırını aşarsa
// down, ilk 5 ad iletide; görev ucu yoksa (v1/v3, 404) atlanır. org kuruluş
// adıyla, tasks (virgülle, sonda * önek) görev adıyla süzer. Yalnız okuma;
// yönlendirme izlenmez, belirteç iletiye girmez.

type InfluxDBConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token,omitempty"`
	Org       string `json:"org,omitempty"`
	Tasks     string `json:"tasks,omitempty"`
	MaxFailed int    `json:"max_failed"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type influxDBChecker struct{}

func init() { Register("influxdb", influxDBChecker{}) }

func (influxDBChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c InfluxDBConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/health", "/ping", "/api/v2"} {
		c.URL = strings.TrimSuffix(c.URL, s)
	}
	c.URL = strings.TrimRight(c.URL, "/")
	if c.URL == "" {
		return nil, invalid("InfluxDB adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("InfluxDB adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	for _, p := range []string{"Token ", "token ", "Bearer ", "bearer "} {
		c.Token = strings.TrimSpace(strings.TrimPrefix(c.Token, p))
	}
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t") {
		return nil, invalid("InfluxDB belirteci geçersiz")
	}
	c.Org = strings.TrimSpace(c.Org)
	if len(c.Org) > 200 || strings.ContainsAny(c.Org, "\r\n") {
		return nil, invalid("InfluxDB kuruluş adı geçersiz")
	}
	parts := argocdList(c.Tasks)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("InfluxDB görev süzgeci çok uzun")
	}
	c.Tasks = strings.Join(parts, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("En çok başarısız görev 0-100000 olmalı")
	}
	return encode(c), nil
}

func (influxDBChecker) Target(raw json.RawMessage) string {
	var c InfluxDBConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// influxAuthMsg 401/403 yanıtını açıklar.
func influxAuthMsg(code int, token string) string {
	if token == "" {
		return fmt.Sprintf("InfluxDB belirteç istiyor (HTTP %d): belirteç girin", code)
	}
	return fmt.Sprintf("InfluxDB belirteci reddedildi (HTTP %d)", code)
}

// influxOther yönlendirme ve beklenmeyen kodları açıklar.
func influxOther(code int) string {
	if code >= 300 && code < 400 {
		return fmt.Sprintf("InfluxDB yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("InfluxDB yanıtı HTTP %d", code)
}

const influxUnreadable = "InfluxDB yanıtı okunamadı: adres InfluxDB değil olabilir"

// influxHealth /health yanıtını değerlendirir (saf). found=false: uç yok, /ping
// denenmeli. msg boşsa sağlıklı.
func influxHealth(code int, ctype, verHdr string, body []byte, token string) (found bool, version, msg string) {
	switch {
	case code == http.StatusNotFound:
		return false, "", ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return true, "", influxAuthMsg(code, token)
	case code != http.StatusOK && code != http.StatusServiceUnavailable:
		return true, "", influxOther(code)
	}
	ct := strings.ToLower(ctype)
	if strings.Contains(ct, "json") {
		var h struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &h) != nil || h.Status == "" {
			return true, "", influxUnreadable
		}
		version = h.Version
		if version == "" {
			version = verHdr
		}
		if !strings.EqualFold(h.Status, "pass") {
			m := strings.TrimSpace(h.Message)
			if m == "" {
				m = h.Status
			}
			return true, version, "InfluxDB sağlıklı değil: " + truncate(m, 200)
		}
		return true, version, ""
	}
	// v3 düz metin "OK" döner; sürüm başlıkta.
	if code == http.StatusOK && !strings.Contains(ct, "html") && strings.EqualFold(strings.TrimSpace(string(body)), "ok") {
		return true, verHdr, ""
	}
	if code == http.StatusServiceUnavailable {
		return true, verHdr, "InfluxDB sağlıklı değil (HTTP 503)"
	}
	return true, "", influxUnreadable
}

type influxTask struct {
	Name          string `json:"name"`
	Status        string `json:"status"`
	LastRunStatus string `json:"lastRunStatus"`
}

// influxTasksVerdict görev listesini değerlendirir (saf).
func influxTasksVerdict(c InfluxDBConfig, tasks []influxTask) (ok bool, total int, failed []string, msg string) {
	var names []string
	if c.Tasks != "" {
		names = strings.Split(c.Tasks, ",")
	}
	for _, t := range tasks {
		if names != nil && !netbirdMatch(names, t.Name) {
			continue
		}
		if !strings.EqualFold(t.Status, "active") {
			continue
		}
		total++
		if strings.EqualFold(t.LastRunStatus, "failed") {
			failed = append(failed, truncate(t.Name, 60))
		}
	}
	if total == 0 && c.Tasks != "" {
		return false, 0, nil, "InfluxDB: süzgece uyan etkin görev yok"
	}
	if len(failed) > c.MaxFailed {
		list := failed
		if len(list) > 5 {
			list = list[:5]
		}
		return false, total, failed, fmt.Sprintf("InfluxDB: %d görev başarısız: %s", len(failed), strings.Join(list, ", "))
	}
	return true, total, failed, ""
}

func (influxDBChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c InfluxDBConfig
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
	type resp struct {
		code   int
		ctype  string
		verHdr string
		body   []byte
	}
	get := func(path string) (resp, string) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return resp{}, describeErr(ctx, err)
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Token "+c.Token)
		}
		r, err := client.Do(req)
		if err != nil {
			return resp{}, describeErr(ctx, err)
		}
		defer r.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(r.Body, 16<<20))
		return resp{r.StatusCode, r.Header.Get("Content-Type"), r.Header.Get("X-Influxdb-Version"), body}, ""
	}
	start := time.Now()
	fail := func(msg string) Result {
		r := down(msg)
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	h, msg := get("/health")
	if msg != "" {
		return fail(msg)
	}
	found, version, msg := influxHealth(h.code, h.ctype, h.verHdr, h.body, c.Token)
	if !found {
		p, m := get("/ping")
		if m != "" {
			return fail(m)
		}
		switch {
		case p.code == http.StatusUnauthorized || p.code == http.StatusForbidden:
			return fail(influxAuthMsg(p.code, c.Token))
		case p.code != http.StatusNoContent && p.code != http.StatusOK:
			return fail(influxOther(p.code))
		case p.verHdr == "":
			return fail(influxUnreadable)
		}
		version = p.verHdr
	}
	ping := time.Since(start).Milliseconds()
	if msg != "" {
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	version = truncate(strings.TrimSpace(version), 40)
	prefix := "InfluxDB çalışıyor"
	if version != "" {
		prefix = fmt.Sprintf("InfluxDB çalışıyor (sürüm %s)", version)
	}
	if c.Token == "" || !found {
		return Result{Up: true, PingMs: ping, Message: prefix}
	}
	q := url.Values{"limit": {"500"}}
	if c.Org != "" {
		q.Set("org", c.Org)
	}
	t, msg := get("/api/v2/tasks?" + q.Encode())
	if msg != "" {
		r := down(msg)
		r.PingMs = ping
		return r
	}
	switch {
	case t.code == http.StatusNotFound:
		// v1/v3: görev ucu yok.
		return Result{Up: true, PingMs: ping, Message: prefix}
	case t.code == http.StatusUnauthorized || t.code == http.StatusForbidden:
		return Result{Up: false, PingMs: ping, Message: influxAuthMsg(t.code, c.Token)}
	case t.code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: influxOther(t.code)}
	}
	var tl struct {
		Tasks []influxTask `json:"tasks"`
	}
	if !strings.Contains(strings.ToLower(t.ctype), "json") || json.Unmarshal(t.body, &tl) != nil || tl.Tasks == nil {
		return Result{Up: false, PingMs: ping, Message: influxUnreadable}
	}
	ok, total, failed, m := influxTasksVerdict(c, tl.Tasks)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	if version != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("InfluxDB çalışıyor (sürüm %s): %d görev, %d başarısız", version, total, len(failed))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("InfluxDB çalışıyor: %d görev, %d başarısız", total, len(failed))}
}
