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

// Prometheus hedef sağlığı: GET <adres>/api/v1/targets?state=active okunur;
// health "down" olan hedef sayısı max_down'u aşarsa down. jobs doluysa yalnız
// o işlerin hedeflerine bakılır; yazılan iş hiç hedef vermiyorsa down (yanlış ad
// ya da kazıma yapılandırması değişti). "unknown" (henüz kazınmamış) sayılmaz.
// Basic kimlik ya da Bearer belirteç isteğe bağlı (vekil/Mimir/VictoriaMetrics).

type PromTargetsConfig struct {
	URL       string   `json:"url"` // ör. http://prometheus:9090 ya da https://x/prometheus
	Jobs      string   `json:"jobs,omitempty"` // virgülle ayrılmış iş adları
	MaxDown   int      `json:"max_down"`
	Username  string   `json:"username,omitempty"`
	Password  string   `json:"password,omitempty"`
	Token     string   `json:"token,omitempty"`
	IgnoreTLS bool     `json:"ignore_tls"`
}

type promTargetsChecker struct{}

func init() { Register("prom_targets", promTargetsChecker{}) }

// promPages Prometheus arayüzünün sayfaları; tarayıcıdan kopyalanan adresten düşülür.
var promPages = []string{"/targets", "/graph", "/query", "/alerts", "/rules", "/service-discovery"}

func (promTargetsChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PromTargetsConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, promPages...)
	if c.URL == "" {
		return nil, invalid("Prometheus adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Prometheus adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil || strings.Contains(u.Path, "/api/") {
		return nil, invalid("Prometheus adresi sorgu, kimlik ya da /api/ yolu içermemeli")
	}
	c.URL = u.Scheme + "://" + u.Host + strings.TrimRight(u.EscapedPath(), "/")
	var jobs []string
	seen := map[string]bool{}
	for _, j := range strings.Split(c.Jobs, ",") {
		j = strings.TrimSpace(j)
		if j == "" || seen[j] {
			continue
		}
		if len(j) > 200 {
			return nil, invalid("İş adı en çok 200 karakter olabilir")
		}
		seen[j] = true
		jobs = append(jobs, j)
	}
	if len(jobs) > 50 {
		return nil, invalid("En çok 50 iş adı girilebilir")
	}
	c.Jobs = strings.Join(jobs, ",")
	if c.MaxDown < 0 || c.MaxDown > 100000 {
		return nil, invalid("Çalışmayan hedef sınırı 0-100000 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	c.Token = strings.TrimSpace(c.Token)
	if strings.ContainsAny(c.Token, " \r\n") {
		return nil, invalid("Belirteç geçersiz")
	}
	if c.Token != "" && c.Username != "" {
		return nil, invalid("Kullanıcı adı ile belirteç birlikte kullanılamaz")
	}
	return encode(c), nil
}

func (promTargetsChecker) Target(raw json.RawMessage) string {
	var c PromTargetsConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type promTarget struct {
	Labels     map[string]string `json:"labels"`
	ScrapePool string            `json:"scrapePool"`
	Health     string            `json:"health"`
	LastError  string            `json:"lastError"`
}

type promTargetsResp struct {
	Status string `json:"status"`
	Data   struct {
		ActiveTargets []promTarget `json:"activeTargets"`
	} `json:"data"`
}

func (promTargetsChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PromTargetsConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/v1/targets?state=active", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Token != "" {
		req.Header.Set("Authorization", "Bearer "+c.Token)
	} else if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prometheus kimliği reddetti (HTTP %d)", resp.StatusCode)}
	}
	var pr promTargetsResp
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &pr) != nil || pr.Status != "success" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Prometheus /api/v1/targets ucu gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return promTargetsVerdict(c, pr.Data.ActiveTargets, ping)
}

func promTargetJob(t promTarget) string {
	if j := t.Labels["job"]; j != "" {
		return j
	}
	return t.ScrapePool
}

// promTargetsVerdict etkin hedefleri yapılandırmaya göre değerlendirir (saf).
func promTargetsVerdict(c PromTargetsConfig, targets []promTarget, ping int64) Result {
	var jobs []string
	if c.Jobs != "" {
		jobs = strings.Split(c.Jobs, ",")
	}
	want := map[string]bool{}
	for _, j := range jobs {
		want[j] = true
	}
	found := map[string]bool{}
	total := 0
	var bad []string
	firstErr := ""
	for _, t := range targets {
		job := promTargetJob(t)
		if len(want) > 0 && !want[job] {
			continue
		}
		found[job] = true
		total++
		if t.Health == "down" {
			inst := t.Labels["instance"]
			if inst == "" {
				inst = "?"
			}
			bad = append(bad, job+"/"+inst)
			if firstErr == "" && t.LastError != "" {
				firstErr = t.LastError
				if len(firstErr) > 160 {
					firstErr = firstErr[:160] + "..."
				}
			}
		}
	}
	var missing []string
	for _, j := range jobs {
		if !found[j] {
			missing = append(missing, j)
		}
	}
	if len(missing) > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Prometheus'ta hedefi olmayan iş: %s", patroniList(missing))}
	}
	if total == 0 {
		return Result{Up: false, PingMs: ping, Message: "Prometheus'ta etkin hedef yok"}
	}
	if len(bad) > c.MaxDown {
		msg := fmt.Sprintf("%d/%d hedef çalışmıyor (sınır %d): %s", len(bad), total, c.MaxDown, patroniList(bad))
		if firstErr != "" {
			msg += "; " + fmt.Sprintf("hata: %s", firstErr)
		}
		return Result{Up: false, PingMs: ping, Message: msg}
	}
	msg := fmt.Sprintf("%d hedef, %d iş", total, len(found))
	if len(bad) > 0 {
		msg += "; " + fmt.Sprintf("çalışmayan: %s", patroniList(bad))
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
