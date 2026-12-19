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
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Prometheus Pushgateway izleyicisi (varsayılan 9091). /-/healthy 200
// değilse down. /api/v1/metrics okunur: her grup (job + gruplama
// etiketleri) için push_time_seconds ile son başarılı itmenin yaşı
// max_age_min sınırını aşarsa (toplu iş/cron artık çalışmıyor) ve
// last_push_successful false ise (son itme reddedildi) down. jobs
// süzgeci doluysa yalnız o işler değerlendirilir; hiç grubu olmayan iş
// de down sayılır (iş hiç itmemiş ya da grubu silinmiş).

type PushgatewayConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:9091
	MaxAgeMin int    `json:"max_age_min,omitempty"`
	Jobs      string `json:"jobs,omitempty"` // virgülle ayrılmış job adları
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type pushgatewayChecker struct{}

func init() { Register("pushgateway", pushgatewayChecker{}) }

func (pushgatewayChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PushgatewayConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Pushgateway adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Pushgateway adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Pushgateway adresinde sorgu ya da kimlik olmamalı")
	}
	if c.MaxAgeMin < 0 || c.MaxAgeMin > 525600 {
		return nil, invalid("İtme yaşı sınırı 0-525600 dakika arasında olmalı")
	}
	jobs := bsTubes(c.Jobs)
	if len(jobs) > 50 {
		return nil, invalid("En çok 50 iş adı girilebilir")
	}
	c.Jobs = strings.Join(jobs, ",")
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (pushgatewayChecker) Target(raw json.RawMessage) string {
	var c PushgatewayConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// pgGroup bir Pushgateway grubunun değerlendirmeye giren alanları.
type pgGroup struct {
	Labels   map[string]string
	OK       bool
	PushTime float64 // unix sn; 0 = bilinmiyor
}

type pgFamily struct {
	Metrics []struct {
		Value string `json:"value"`
	} `json:"metrics"`
}

// pgParse /api/v1/metrics yanıtını gruplara çevirir (saf).
func pgParse(body []byte) ([]pgGroup, error) {
	var resp struct {
		Status string                       `json:"status"`
		Data   []map[string]json.RawMessage `json:"data"`
	}
	if err := json.Unmarshal(body, &resp); err != nil {
		return nil, err
	}
	if resp.Status != "success" {
		return nil, fmt.Errorf("status %q", resp.Status)
	}
	out := make([]pgGroup, 0, len(resp.Data))
	for _, d := range resp.Data {
		g := pgGroup{OK: true}
		json.Unmarshal(d["labels"], &g.Labels)
		if v, ok := d["last_push_successful"]; ok {
			json.Unmarshal(v, &g.OK)
		}
		var f pgFamily
		if json.Unmarshal(d["push_time_seconds"], &f) == nil && len(f.Metrics) > 0 {
			g.PushTime, _ = strconv.ParseFloat(f.Metrics[0].Value, 64)
		}
		out = append(out, g)
	}
	return out, nil
}

// pgName grubu iletide gösterilecek biçimde adlandırır: job ve varsa
// diğer gruplama etiketleri (instance boşsa yazılmaz).
func pgName(g pgGroup) string {
	name := g.Labels["job"]
	var extra []string
	for k, v := range g.Labels {
		if k != "job" && v != "" {
			extra = append(extra, k+"="+v)
		}
	}
	sort.Strings(extra)
	if len(extra) > 0 {
		name += "{" + strings.Join(extra, ",") + "}"
	}
	return name
}

func pgAge(sec float64) string {
	d := time.Duration(sec * float64(time.Second)).Round(time.Minute)
	if d < time.Minute {
		return "<1m"
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm", int(d.Minutes()))
	}
	if d < 48*time.Hour {
		return fmt.Sprintf("%dh%dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd", int(d.Hours()/24))
}

// pgVerdict grupları değerlendirir (saf).
func pgVerdict(c PushgatewayConfig, groups []pgGroup, now time.Time, ping int64) Result {
	jobs := bsTubes(c.Jobs)
	want := map[string]bool{}
	for _, j := range jobs {
		want[j] = true
	}
	seen := map[string]bool{}
	var sel []pgGroup
	for _, g := range groups {
		if len(want) > 0 && !want[g.Labels["job"]] {
			continue
		}
		seen[g.Labels["job"]] = true
		sel = append(sel, g)
	}
	sort.Slice(sel, func(i, j int) bool { return pgName(sel[i]) < pgName(sel[j]) })
	var bad []string
	for _, j := range jobs {
		if !seen[j] {
			bad = append(bad, fmt.Sprintf("%s: grup yok (hiç itilmemiş)", j))
		}
	}
	oldest, oldestName := -1.0, ""
	for _, g := range sel {
		n := pgName(g)
		if !g.OK {
			bad = append(bad, n+": son itme başarısız")
		}
		if g.PushTime <= 0 {
			continue
		}
		age := now.Sub(time.Unix(0, int64(g.PushTime*1e9))).Seconds()
		if age < 0 {
			age = 0
		}
		if c.MaxAgeMin > 0 && age > float64(c.MaxAgeMin)*60 {
			bad = append(bad, fmt.Sprintf("%s: son itme %s önce (en çok %d dk)", n, pgAge(age), c.MaxAgeMin))
		}
		if age > oldest {
			oldest, oldestName = age, n
		}
	}
	if len(bad) > 0 {
		msg := "Pushgateway: " + strings.Join(bad, "; ")
		if len(msg) > 600 {
			msg = msg[:600] + " ..."
		}
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	if len(sel) == 0 {
		return Result{Up: true, PingMs: ping, Message: "Pushgateway sağlıklı: hiç grup yok"}
	}
	if oldest < 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Pushgateway sağlıklı: %d grup", len(sel))}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Pushgateway sağlıklı: %d grup, en eski itme %s önce (%s)", len(sel), pgAge(oldest), oldestName)}
}

func (pushgatewayChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PushgatewayConfig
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
	get := func(path string) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Pushgateway yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin", resp.StatusCode)}
		}
		return resp.StatusCode, body, nil
	}
	code, _, r := get("/-/healthy")
	if r != nil {
		return *r
	}
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Yanıt Pushgateway gibi görünmüyor (HTTP 404): adres Pushgateway adresi olmalı (varsayılan 9091)"}
	}
	if code != http.StatusOK {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("Pushgateway sağlıksız (HTTP %d)", code)}
	}
	code, body, r := get("/api/v1/metrics")
	if r != nil {
		return *r
	}
	ping := time.Since(start).Milliseconds()
	if code != http.StatusOK {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Pushgateway metrik API'si yanıt vermedi (HTTP %d)", code)}
	}
	groups, err := pgParse(body)
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: "Pushgateway metrik API yanıtı okunamadı"}
	}
	return pgVerdict(c, groups, time.Now(), ping)
}
