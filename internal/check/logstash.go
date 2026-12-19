package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Logstash izleyicisi: izleme API'sinin /_node/stats/pipelines ucu okunur
// (varsayılan port 9600). Genel durum red ise (yellow yalnız fail_yellow ile)
// çalışmıyor sayılır. pipelines verilirse yalnız onlara bakılır, yanıtta
// olmayan pipeline çalışmıyor sayılır. max_queue_pct > 0 ise kalıcı kuyruğun
// (persisted queue) doluluğu bu yüzdeyi aşan pipeline çalışmıyor sayılır.
// check_reloads açıksa son yapılandırma yeniden yüklemesi başarısız olan
// pipeline çalışmıyor sayılır, hata iletide gösterilir.

const logstashStatsPath = "/_node/stats/pipelines"

var logstashNameRe = regexp.MustCompile(`^[A-Za-z0-9_.-]{1,100}$`)

type LogstashConfig struct {
	URL          string  `json:"url"`                 // ör. http://10.0.0.5:9600
	Pipelines    string  `json:"pipelines,omitempty"` // virgülle ayrılmış: yalnız bunlar
	MaxQueuePct  float64 `json:"max_queue_pct,omitempty"`
	FailYellow   bool    `json:"fail_yellow,omitempty"`
	CheckReloads bool    `json:"check_reloads,omitempty"`
	Username     string  `json:"username,omitempty"`
	Password     string  `json:"password,omitempty"`
	IgnoreTLS    bool    `json:"ignore_tls"`
}

type logstashChecker struct{}

func init() { Register("logstash", logstashChecker{}) }

func (logstashChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LogstashConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Logstash adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Logstash adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Logstash adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Pipelines)
	if len(list) > 50 {
		return nil, invalid("En çok 50 pipeline adı girilebilir")
	}
	for _, n := range list {
		if !logstashNameRe.MatchString(n) {
			return nil, invalid("Geçersiz pipeline adı: %s", n)
		}
	}
	c.Pipelines = strings.Join(list, ",")
	if c.MaxQueuePct < 0 || c.MaxQueuePct > 100 {
		return nil, invalid("Kuyruk doluluk sınırı 0-100 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 255 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("Kullanıcı adı geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (logstashChecker) Target(raw json.RawMessage) string {
	var c LogstashConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type logstashQueue struct {
	Type     string `json:"type"`
	Capacity *struct {
		QueueSize    int64 `json:"queue_size_in_bytes"`
		MaxQueueSize int64 `json:"max_queue_size_in_bytes"`
	} `json:"capacity"`
	QueueSize    int64 `json:"queue_size_in_bytes"`
	MaxQueueSize int64 `json:"max_queue_size_in_bytes"`
}

type logstashPipeline struct {
	Queue   *logstashQueue `json:"queue"`
	Reloads struct {
		Failures    int64      `json:"failures"`
		LastSuccess *time.Time `json:"last_success_timestamp"`
		LastFailure *time.Time `json:"last_failure_timestamp"`
		LastError   *struct {
			Message string `json:"message"`
		} `json:"last_error"`
	} `json:"reloads"`
}

type logstashStats struct {
	Version   string                      `json:"version"`
	Status    string                      `json:"status"`
	Pipelines map[string]logstashPipeline `json:"pipelines"`
}

func (logstashChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LogstashConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+logstashStatsPath, nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	if c.Username != "" {
		req.SetBasicAuth(c.Username, c.Password)
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return down(describeErr(ctx, err))
	}
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Logstash yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin", resp.StatusCode)}
	}
	var s logstashStats
	if resp.StatusCode != http.StatusOK || json.Unmarshal(body, &s) != nil || s.Pipelines == nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt Logstash izleme API'si gibi görünmüyor (HTTP %d)", resp.StatusCode)}
	}
	return logstashVerdict(c, s, ping)
}

// logstashVerdict genel durumu ve pipeline başına kuyruk/yeniden yükleme
// durumunu değerlendirir (saf).
func logstashVerdict(c LogstashConfig, s logstashStats, ping int64) Result {
	var bad []string
	switch strings.ToLower(s.Status) {
	case "red":
		bad = append(bad, "durum red")
	case "yellow":
		if c.FailYellow {
			bad = append(bad, "durum yellow")
		}
	}
	names := caddyList(c.Pipelines)
	if len(names) == 0 {
		for n := range s.Pipelines {
			if !strings.HasPrefix(n, ".") { // .monitoring-logstash gibi iç pipeline'lar
				names = append(names, n)
			}
		}
		sort.Strings(names)
	}
	maxPct := -1.0
	for _, n := range names {
		p, ok := s.Pipelines[n]
		if !ok {
			bad = append(bad, fmt.Sprintf("%s (bulunamadı)", n))
			continue
		}
		if q := p.Queue; q != nil && strings.EqualFold(q.Type, "persisted") {
			size, max := q.QueueSize, q.MaxQueueSize
			if q.Capacity != nil && q.Capacity.MaxQueueSize > 0 {
				size, max = q.Capacity.QueueSize, q.Capacity.MaxQueueSize
			}
			if max > 0 {
				pct := float64(size) * 100 / float64(max)
				if pct > maxPct {
					maxPct = pct
				}
				if c.MaxQueuePct > 0 && pct > c.MaxQueuePct {
					bad = append(bad, fmt.Sprintf("%s (kuyruk %%%.1f)", n, pct))
				}
			}
		}
		r := p.Reloads
		if c.CheckReloads && r.LastFailure != nil && (r.LastSuccess == nil || r.LastFailure.After(*r.LastSuccess)) {
			s := n + " (yeniden yükleme başarısız"
			if r.LastError != nil {
				if e := strings.TrimSpace(r.LastError.Message); e != "" {
					if len(e) > 160 {
						e = e[:160] + "..."
					}
					s += ": " + e
				}
			}
			bad = append(bad, s+")")
		}
	}
	if len(names) == 0 && len(bad) == 0 {
		bad = append(bad, "çalışan pipeline yok")
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Logstash sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("Logstash sağlıklı: %d pipeline", len(names))
	if maxPct >= 0 {
		msg += fmt.Sprintf(", en dolu kuyruk %%%.1f", maxPct)
	}
	if s.Version != "" {
		msg += " (" + s.Version + ")"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
