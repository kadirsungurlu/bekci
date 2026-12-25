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

// GitLab sağlık izleyicisi: kimlik istemeyen sağlık uçları okunur.
//   - readiness: /-/readiness?all=1 (veritabanı, Redis, Gitaly, kuyruklar...)
//     Yanıt {"status":"ok","db_check":[{"status":"ok"}],"gitaly_check":
//     [{"status":"failed","message":"...","labels":{"shard":"default"}}]};
//     ok dışı alt denetimlerin adları (shard) ve iletisi gösterilir.
//   - liveness:  /-/liveness (Puma ayakta mı)
// Uçlar yalnız izleme izin listesindeki IP'lere açıktır (varsayılan
// 127.0.0.0/8); liste dışı istek 404 alır.

type GitLabConfig struct {
	URL       string `json:"url"`               // ör. https://gitlab.example.com (yol öneki olabilir)
	Mode      string `json:"mode,omitempty"`    // readiness (varsayılan), liveness
	Exclude   string `json:"exclude,omitempty"` // virgülle ayrılmış: yok sayılan denetimler
	IgnoreTLS bool   `json:"ignore_tls"`
}

type gitlabChecker struct{}

func init() { Register("gitlab", gitlabChecker{}) }

// gitlabKoku tarayıcıdan kopyalanan GitLab sayfa adresini (/users/sign_in,
// /admin/runners, /groups/<ad>/-/runners, /-/readiness) sunucu köküne indirir.
func gitlabKoku(raw string) string {
	return panoKoku(raw, "-", "users", "admin", "groups", "dashboard", "explore", "help", "api")
}

func (gitlabChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GitLabConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = gitlabKoku(c.URL)
	if c.URL == "" {
		return nil, invalid("GitLab adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("GitLab adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("GitLab adresinde sorgu ya da kimlik olmamalı")
	}
	switch c.Mode {
	case "":
		c.Mode = "readiness"
	case "readiness", "liveness":
	default:
		return nil, invalid("Geçersiz GitLab denetim kipi")
	}
	var ex []string
	seen := map[string]bool{}
	for _, e := range strings.Split(c.Exclude, ",") {
		e = strings.ToLower(strings.TrimSpace(e))
		if e == "" || seen[e] {
			continue
		}
		if len(e) > 64 || len(ex) >= 20 {
			return nil, invalid("GitLab yok sayılan denetim listesi geçersiz")
		}
		if !strings.HasSuffix(e, "_check") {
			e += "_check"
		}
		seen[e] = true
		ex = append(ex, e)
	}
	c.Exclude = strings.Join(ex, ",")
	if c.Mode != "readiness" {
		c.Exclude = ""
	}
	return encode(c), nil
}

func (gitlabChecker) Target(raw json.RawMessage) string {
	var c GitLabConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (gitlabChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GitLabConfig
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
	path := "/-/readiness?all=1"
	if c.Mode == "liveness" {
		path = "/-/liveness"
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 256<<10))
	resp.Body.Close()
	var ex []string
	if c.Exclude != "" {
		ex = strings.Split(c.Exclude, ",")
	}
	return gitlabVerdict(resp.StatusCode, body, ex, time.Since(start).Milliseconds())
}

type gitlabProbe struct {
	Status  string            `json:"status"`
	Message string            `json:"message"`
	Labels  map[string]string `json:"labels"`
}

func gitlabPumaYok(code int) string {
	return fmt.Sprintf("GitLab web sunucusu (Puma ya da Workhorse) yanıt vermiyor (HTTP %d): GitLab açılıyor ya da durmuş olabilir", code)
}

// gitlabVerdict yanıtı değerlendirir (saf).
func gitlabVerdict(code int, body []byte, exclude []string, ping int64) Result {
	if code == http.StatusNotFound {
		return Result{Up: false, PingMs: ping, Message: "GitLab sağlık ucu bulunamadı (HTTP 404): denetleyen IP gitlab_rails['monitoring_whitelist'] listesinde olmalı"}
	}
	if code >= 300 && code < 400 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("GitLab sağlık ucu yönlendirdi (HTTP %d): adres ya da yol öneki yanlış", code)}
	}
	if code == http.StatusBadGateway || code == http.StatusGatewayTimeout {
		// nginx/workhorse ayakta, Puma değil: {"error":"Bad Gateway","status":502}
		return Result{Up: false, PingMs: ping, Message: gitlabPumaYok(code)}
	}
	var top map[string]json.RawMessage
	if err := json.Unmarshal(body, &top); err != nil || top["status"] == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt GitLab sağlık ucu gibi görünmüyor (HTTP %d)", code)}
	}
	var status string
	json.Unmarshal(top["status"], &status)
	skip := map[string]bool{}
	for _, e := range exclude {
		skip[e] = true
	}
	names := make([]string, 0, len(top))
	for k := range top {
		if strings.HasSuffix(k, "_check") {
			names = append(names, k)
		}
	}
	sort.Strings(names)
	// Redis durunca on kadar denetim aynı hatayı verir: adlar hataya göre toplanır.
	var order []string
	byErr := map[string][]string{}
	checked := 0
	for _, k := range names {
		if skip[k] {
			continue
		}
		var probes []gitlabProbe
		if json.Unmarshal(top[k], &probes) != nil {
			var one gitlabProbe
			if json.Unmarshal(top[k], &one) != nil {
				continue
			}
			probes = []gitlabProbe{one}
		}
		checked++
		for _, p := range probes {
			if p.Status == "ok" {
				continue
			}
			d := k
			if s := p.Labels["shard"]; s != "" {
				d += "/" + s
			}
			m := strings.TrimSpace(p.Message)
			// "unexpected Cache check result: <hata>" ön eki yalnız adı yineler
			if _, rest, ok := strings.Cut(m, " check result: "); ok && strings.HasPrefix(m, "unexpected ") {
				m = rest
			}
			// PostgreSQL hatası çok satırlıdır; tek satıra iner (çeviri de tek satır ister)
			m = truncate(strings.Join(strings.Fields(m), " "), 160)
			if byErr[m] == nil {
				order = append(order, m)
			}
			byErr[m] = append(byErr[m], d)
		}
	}
	if len(order) > 0 {
		var bad []string
		for _, m := range order {
			d := ghFirst(byErr[m])
			if m != "" {
				d += ": " + m
			}
			bad = append(bad, d)
		}
		if len(bad) > 5 {
			bad = append(bad[:5], "...")
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("GitLab sağlıksız: %s (HTTP %d)", strings.Join(bad, "; "), code)}
	}
	healthy := code == http.StatusOK && status == "ok"
	// Sorunlu denetimlerin hepsi yok sayıldıysa üst durum (503/failed) da sayılmaz.
	if !healthy && len(exclude) > 0 && len(names) > 0 && (code == http.StatusOK || code == http.StatusServiceUnavailable) {
		healthy = true
	}
	if healthy {
		if checked > 0 {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("GitLab sağlıklı (%d denetim)", checked)}
		}
		return Result{Up: true, PingMs: ping, Message: "GitLab ayakta"}
	}
	return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("GitLab sağlıksız (HTTP %d)", code)}
}
