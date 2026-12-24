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
	"unicode"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Apache Flink izleyicisi: JobManager REST API'si (varsayılan port 8081).
// /overview ile görev yöneticisi (TaskManager) sayısı, /jobs/overview ile
// işler okunur. Aynı adla yeniden gönderilen işlerde yalnız en son başlatılan
// sayılır; durumu FAILED, FAILING ya da RESTARTING olan iş sayısı max_failed'i
// aşarsa çalışmıyor sayılır. jobs verilirse (ad ya da iş kimliği) yalnız
// onlara bakılır ve RUNNING olmayan iş çalışmıyor sayılır.

const (
	flinkOverviewPath = "/overview"
	flinkJobsPath     = "/jobs/overview"
)

type FlinkConfig struct {
	URL             string `json:"url"`            // ör. http://10.0.0.5:8081
	Jobs            string `json:"jobs,omitempty"` // virgülle ayrılmış ad ya da iş kimliği
	MaxFailed       int    `json:"max_failed,omitempty"`
	MinTaskManagers int    `json:"min_taskmanagers,omitempty"`
	Username        string `json:"username,omitempty"`
	Password        string `json:"password,omitempty"`
	IgnoreTLS       bool   `json:"ignore_tls"`
}

type flinkChecker struct{}

func init() { Register("flink", flinkChecker{}) }

func flinkNameOK(s string) bool {
	if len(s) > 200 {
		return false
	}
	for _, r := range s {
		if unicode.IsControl(r) {
			return false
		}
	}
	return true
}

func (flinkChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FlinkConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Flink adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Flink adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Flink adresinde sorgu ya da kimlik olmamalı")
	}
	list := caddyList(c.Jobs)
	if len(list) > 50 {
		return nil, invalid("En çok 50 iş adı girilebilir")
	}
	for _, n := range list {
		if !flinkNameOK(n) {
			return nil, invalid("Geçersiz iş adı: %s", n)
		}
	}
	c.Jobs = strings.Join(list, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 10000 {
		return nil, invalid("Başarısız iş sınırı 0-10000 arasında olmalı")
	}
	if c.MinTaskManagers < 0 || c.MinTaskManagers > 10000 {
		return nil, invalid("Görev yöneticisi sınırı 0-10000 arasında olmalı")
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

func (flinkChecker) Target(raw json.RawMessage) string {
	var c FlinkConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type flinkOverview struct {
	TaskManagers *int   `json:"taskmanagers"`
	SlotsTotal   int    `json:"slots-total"`
	SlotsFree    int    `json:"slots-available"`
	Version      string `json:"flink-version"`
}

type flinkJob struct {
	ID    string `json:"jid"`
	Name  string `json:"name"`
	State string `json:"state"`
	Start int64  `json:"start-time"`
}

type flinkJobs struct {
	Jobs *[]flinkJob `json:"jobs"`
}

func (flinkChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c FlinkConfig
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
	get := func(path string, v any) (bool, Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return false, down(err.Error())
		}
		req.Header.Set("Accept", "application/json")
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return false, down(describeErr(ctx, err))
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return false, down(describeErr(ctx, err))
		}
		if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
			return false, down(fmt.Sprintf("Flink yetki reddi (HTTP %d): kullanıcı adı ve parolayı denetleyin", resp.StatusCode))
		}
		if resp.StatusCode != http.StatusOK || json.Unmarshal(body, v) != nil {
			return false, down(fmt.Sprintf("Yanıt Flink REST API'si gibi görünmüyor (HTTP %d)", resp.StatusCode))
		}
		return true, Result{}
	}
	start := time.Now()
	var ov flinkOverview
	if ok, r := get(flinkOverviewPath, &ov); !ok {
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	if ov.TaskManagers == nil {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Flink REST API'si gibi görünmüyor (HTTP 200)"}
	}
	var js flinkJobs
	if ok, r := get(flinkJobsPath, &js); !ok {
		r.PingMs = ping
		return r
	}
	if js.Jobs == nil {
		return Result{Up: false, PingMs: ping, Message: "Yanıt Flink REST API'si gibi görünmüyor (HTTP 200)"}
	}
	return flinkVerdict(c, ov, *js.Jobs, ping)
}

func flinkBad(state string) bool {
	switch strings.ToUpper(state) {
	case "FAILED", "FAILING", "RESTARTING":
		return true
	}
	return false
}

// flinkVerdict işleri ve görev yöneticisi sayısını değerlendirir (saf).
func flinkVerdict(c FlinkConfig, ov flinkOverview, jobs []flinkJob, ping int64) Result {
	// Aynı adlı işlerden en son başlatılanı tut (yeniden gönderim).
	latest := map[string]flinkJob{}
	for _, j := range jobs {
		if cur, ok := latest[j.Name]; !ok || j.Start > cur.Start {
			latest[j.Name] = j
		}
	}
	var bad []string
	tm := *ov.TaskManagers
	if c.MinTaskManagers > 0 && tm < c.MinTaskManagers {
		bad = append(bad, fmt.Sprintf("%d görev yöneticisi (en az %d)", tm, c.MinTaskManagers))
	}
	running, failed := 0, 0
	var failedNames []string
	names := caddyList(c.Jobs)
	if len(names) > 0 {
		for _, n := range names {
			j, ok := latest[n]
			if !ok {
				for _, x := range jobs {
					if x.ID == n {
						j, ok = x, true
						break
					}
				}
			}
			if !ok {
				bad = append(bad, fmt.Sprintf("%s (bulunamadı)", n))
				continue
			}
			st := strings.ToUpper(j.State)
			if st == "RUNNING" {
				running++
				continue
			}
			if flinkBad(st) {
				failed++
			}
			bad = append(bad, fmt.Sprintf("%s (%s)", n, st))
		}
	} else {
		keys := make([]string, 0, len(latest))
		for k := range latest {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			st := strings.ToUpper(latest[k].State)
			if st == "RUNNING" {
				running++
			}
			if flinkBad(st) {
				failed++
				failedNames = append(failedNames, fmt.Sprintf("%s (%s)", k, st))
			}
		}
		if failed > c.MaxFailed {
			if len(failedNames) > 5 {
				failedNames = append(failedNames[:5], "...")
			}
			bad = append(bad, fmt.Sprintf("%d başarısız iş (sınır %d): %s", failed, c.MaxFailed, strings.Join(failedNames, ", ")))
		}
	}
	// Görev yöneticisi yokken Flink işleri RUNNING gösterir ama görevler kaynak
	// bekler (gerçek Flink 2.1, SAĞLAM-38): iş çalışmıyor demektir.
	if tm == 0 && running > 0 && c.MinTaskManagers == 0 {
		bad = append(bad, fmt.Sprintf("görev yöneticisi yok, %d iş kaynak bekliyor", running))
	}
	if len(bad) > 0 {
		return Result{Up: false, PingMs: ping, Message: "Flink sağlıksız: " + strings.Join(bad, ", ")}
	}
	msg := fmt.Sprintf("Flink sağlıklı: %d çalışan iş, %d görev yöneticisi, %d/%d boş yuva", running, tm, ov.SlotsFree, ov.SlotsTotal)
	if failed > 0 {
		msg += fmt.Sprintf(", %d başarısız iş", failed)
	}
	if ov.Version != "" {
		msg += " (" + ov.Version + ")"
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
