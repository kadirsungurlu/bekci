package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Redash izleyicisi. GET /status.json "Authorization: Key <anahtar>" ile okunur
// (yönetici kullanıcının API anahtarı gerekir). Uç PostgreSQL ve Redis'e
// erişemezse 500 döner; yanıtta version ve redis_used_memory yoksa down.
// workers açıksa GET /api/admin/queries/rq_status (Redash 10+, RQ) ile çalışan
// sayısı min_workers altındaysa down; max_queue > 0 ise kuyruklarda bekleyen
// iş toplamı sınırı aşarsa down. rq_status yoksa (eski Celery sürümü)
// status.json manager.queues size değerleri kullanılır. Yönlendirme izlenmez.

type RedashConfig struct {
	URL        string `json:"url"`
	APIKey     string `json:"api_key,omitempty"`
	Workers    bool   `json:"workers,omitempty"`
	MinWorkers int    `json:"min_workers,omitempty"`
	MaxQueue   int    `json:"max_queue,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type redashChecker struct{}

func init() { Register("redash", redashChecker{}) }

func (redashChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RedashConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// tarayıcıdan kopyalanan pano adresi (/dashboards/1-ad?p=1, /queries/3#table) köke iner
	c.URL = panoKoku(c.URL, "dashboards", "queries", "alerts", "data_sources", "destinations",
		"users", "groups", "settings", "admin", "public", "query_snippets", "embed", "login")
	c.URL = strings.TrimSuffix(strings.TrimRight(c.URL, "/"), "/status.json")
	if c.URL == "" {
		return nil, invalid("Redash adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Redash adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.APIKey == "" {
		return nil, invalid("Redash API anahtarı gerekli")
	}
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n \t") {
		return nil, invalid("Redash API anahtarı geçersiz")
	}
	if c.MinWorkers < 0 || c.MinWorkers > 1000 {
		return nil, invalid("En az çalışan sayısı 0-1000 olmalı")
	}
	if c.Workers && c.MinWorkers == 0 {
		c.MinWorkers = 1
	}
	if c.MaxQueue < 0 || c.MaxQueue > 10000000 {
		return nil, invalid("Kuyruk sınırı 0-10000000 olmalı")
	}
	return encode(c), nil
}

func (redashChecker) Target(raw json.RawMessage) string {
	var c RedashConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// redashHTTPErr ortak HTTP durum iletisi; 200 ise "".
func redashHTTPErr(code int) string {
	switch {
	case code == http.StatusOK:
		return ""
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("Redash API anahtarı reddedildi (HTTP %d): yönetici kullanıcının anahtarı gerekir", code)
	case code == http.StatusNotFound:
		return "Redash durum ucu bulunamadı (HTTP 404): adresi denetleyin"
	case code >= 300 && code < 400:
		return fmt.Sprintf("Redash yönlendirdi (HTTP %d): API anahtarını ve adresi denetleyin", code)
	case code >= 500:
		return fmt.Sprintf("Redash sağlıksız (HTTP %d): veritabanı ya da Redis erişilemiyor olabilir", code)
	}
	return fmt.Sprintf("Redash yanıtı HTTP %d", code)
}

type redashStatus struct {
	Version         *string         `json:"version"`
	RedisUsedMemory json.RawMessage `json:"redis_used_memory"`
	RedisHuman      string          `json:"redis_used_memory_human"`
	Manager         struct {
		OutdatedQueries json.RawMessage `json:"outdated_queries_count"`
		Queues          map[string]struct {
			Size json.Number `json:"size"`
		} `json:"queues"`
	} `json:"manager"`
}

type redashRQ struct {
	Queues map[string]struct {
		Queued json.Number `json:"queued"`
	} `json:"queues"`
	Workers []struct {
		Name  string `json:"name"`
		State string `json:"state"`
	} `json:"workers"`
}

// queueTotal kuyruk toplamını ve en dolu kuyruğu verir.
func redashQueueTotal(sizes map[string]int64) (int64, string) {
	var total, top int64
	var topName string
	names := make([]string, 0, len(sizes))
	for n := range sizes {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		total += sizes[n]
		if sizes[n] > top {
			top, topName = sizes[n], n
		}
	}
	return total, topName
}

// redashVerdict status.json (ve varsa rq_status) yanıtlarını değerlendirir (saf).
// rqCode 0 ise rq_status istenmedi.
func redashVerdict(c RedashConfig, code int, body []byte, rqCode int, rqBody []byte) (bool, string) {
	if e := redashHTTPErr(code); e != "" {
		return false, e
	}
	var st redashStatus
	if err := json.Unmarshal(body, &st); err != nil || st.Version == nil {
		return false, "Redash durum yanıtı okunamadı: adres Redash değil olabilir"
	}
	ver := truncate(*st.Version, 30)
	if len(st.RedisUsedMemory) == 0 || string(st.RedisUsedMemory) == "null" {
		return false, fmt.Sprintf("Redash %s: Redis bilgisi yok", ver)
	}
	parts := []string{}
	sizes := map[string]int64{}
	rqUsed := false
	if rqCode != 0 {
		switch {
		case rqCode == http.StatusOK:
			var rq redashRQ
			if err := json.Unmarshal(rqBody, &rq); err != nil || rq.Workers == nil {
				return false, fmt.Sprintf("Redash %s: çalışan durumu okunamadı", ver)
			}
			rqUsed = true
			n := 0
			for _, w := range rq.Workers {
				if w.State != "suspended" {
					n++
				}
			}
			if n < c.MinWorkers {
				return false, fmt.Sprintf("Redash %s: %d çalışan var, en az %d gerekli", ver, n, c.MinWorkers)
			}
			parts = append(parts, fmt.Sprintf(", %d çalışan", n))
			for name, q := range rq.Queues {
				v, _ := q.Queued.Int64()
				sizes[name] = v
			}
		case rqCode == http.StatusNotFound:
			// eski Celery sürümü: çalışan sayısı okunamaz, kuyruk status.json'dan
			if c.Workers {
				parts = append(parts, ", çalışan sayısı okunamadı (eski sürüm)")
			}
		default:
			return false, fmt.Sprintf("Redash %s: çalışan durumu alınamadı (HTTP %d)", ver, rqCode)
		}
	}
	if !rqUsed {
		for name, q := range st.Manager.Queues {
			v, _ := q.Size.Int64()
			sizes[name] = v
		}
	}
	total, top := redashQueueTotal(sizes)
	if c.MaxQueue > 0 && total > int64(c.MaxQueue) {
		return false, fmt.Sprintf("Redash %s: kuyrukta %d iş bekliyor (sınır %d, en dolu %s)", ver, total, c.MaxQueue, truncate(top, 40))
	}
	if len(sizes) > 0 {
		parts = append(parts, fmt.Sprintf(", kuyrukta %d iş", total))
	}
	if o := strings.Trim(string(st.Manager.OutdatedQueries), `"`); o != "" && o != "0" && o != "null" && len(o) < 12 {
		parts = append(parts, fmt.Sprintf(", güncel olmayan sorgu %s", o))
	}
	msg := fmt.Sprintf("Redash %s sağlıklı", ver)
	if st.RedisHuman != "" {
		msg = fmt.Sprintf("Redash %s sağlıklı (Redis %s)", ver, truncate(st.RedisHuman, 20))
	}
	return true, msg + strings.Join(parts, "")
}

func (redashChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c RedashConfig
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
	loc := ""
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		req.Header.Set("Authorization", "Key "+c.APIKey)
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		loc = resp.Header.Get("Location")
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/status.json")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		msg := describeErr(ctx, err)
		if errors.Is(ctx.Err(), context.DeadlineExceeded) {
			// Redash 26.9, Redis kapalıyken isteği yanıtlamadan bekletir (SAĞLAM-40d).
			msg = "Redash zaman aşımına uğradı: Redis erişilemiyor olabilir"
		}
		r := down(msg)
		r.PingMs = ping
		return r
	}
	if code >= 300 && code < 400 && strings.Contains(loc, "/login") {
		// geçersiz anahtar 302 ile giriş sayfasına gönderilir
		return Result{PingMs: ping, Message: "Redash API anahtarı geçersiz: giriş sayfasına yönlendirdi"}
	}
	rqCode, rqBody := 0, []byte(nil)
	if code == http.StatusOK && (c.Workers || c.MaxQueue > 0) {
		rqCode, rqBody, err = get("/api/admin/queries/rq_status")
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = ping
			return r
		}
	}
	up, msg := redashVerdict(c, code, body, rqCode, rqBody)
	return Result{Up: up, PingMs: ping, Message: msg}
}
