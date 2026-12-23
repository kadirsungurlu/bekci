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

// n8n izleyicisi. /healthz/readiness (veritabanı bağlantısı ve
// migration'lar hazır; eski sürümde yoksa /healthz) her zaman denetlenir.
// API anahtarı verilirse GET /api/v1/executions?status=error okunur: son
// window_min dakikada biten başarısız yürütme sayısı max_failed sınırını
// aşarsa down. workflows süzgeci verilirse yalnız o iş akışları sayılır.

type N8nConfig struct {
	URL       string `json:"url"` // ör. https://n8n.example.com
	APIKey    string `json:"api_key,omitempty"`
	Workflows string `json:"workflows,omitempty"` // virgülle iş akışı kimlikleri
	MaxFailed int    `json:"max_failed,omitempty"`
	WindowMin int    `json:"window_min,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type n8nChecker struct{}

func init() { Register("n8n", n8nChecker{}) }

// n8nPages bir iş akışı için okunacak en çok sayfa (250'şer kayıt).
const n8nPages = 4

func (n8nChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c N8nConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.APIKey = strings.TrimSpace(c.APIKey)
	if c.URL == "" {
		return nil, invalid("n8n adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("n8n adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("n8n adresinde sorgu ya da kimlik olmamalı")
	}
	wf := bsTubes(c.Workflows)
	if len(wf) > 20 {
		return nil, invalid("En çok 20 iş akışı süzülebilir")
	}
	for _, w := range wf {
		if len(w) > 64 || strings.ContainsAny(w, " /?#&=%") {
			return nil, invalid("İş akışı kimliği geçersiz: %s", w)
		}
	}
	c.Workflows = strings.Join(wf, ",")
	if c.MaxFailed < 0 || c.MaxFailed > 100000 {
		return nil, invalid("Başarısız yürütme sınırı 0-100000 arasında olmalı")
	}
	if c.WindowMin == 0 {
		c.WindowMin = 60
	}
	if c.WindowMin < 5 || c.WindowMin > 1440 {
		return nil, invalid("Pencere 5-1440 dakika arasında olmalı")
	}
	return encode(c), nil
}

func (n8nChecker) Target(raw json.RawMessage) string {
	var c N8nConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// n8nExecutions /api/v1/executions yanıtının kullanılan kısmı.
type n8nExecutions struct {
	Data []struct {
		ID         json.RawMessage `json:"id"`
		WorkflowID json.RawMessage `json:"workflowId"`
		StartedAt  *time.Time      `json:"startedAt"`
		StoppedAt  *time.Time      `json:"stoppedAt"`
	} `json:"data"`
	NextCursor *string `json:"nextCursor"`
}

// n8nCount bir sayfadaki pencere içi kayıtları sayar; sayfa pencerenin
// dışına taştıysa (en eski kayıt pencereden önce) more false döner (saf).
func n8nCount(p n8nExecutions, since time.Time) (n int, more bool) {
	more = true
	for _, e := range p.Data {
		t := e.StoppedAt
		if t == nil {
			t = e.StartedAt
		}
		if t == nil {
			continue
		}
		if t.Before(since) {
			more = false
			continue
		}
		n++
	}
	return n, more && p.NextCursor != nil && *p.NextCursor != ""
}

func (n8nChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c N8nConfig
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
	get := func(path string, auth bool) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if auth {
			req.Header.Set("X-N8N-API-KEY", c.APIKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := down(describeErr(ctx, err))
			r.PingMs = time.Since(start).Milliseconds()
			return 0, nil, &r
		}
		defer resp.Body.Close()
		body, err := io.ReadAll(io.LimitReader(resp.Body, 8<<20))
		if err != nil {
			return 0, nil, &Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: describeErr(ctx, err)}
		}
		return resp.StatusCode, body, nil
	}
	code, hb, r := get("/healthz/readiness", false)
	if r != nil {
		return *r
	}
	probe := "/healthz/readiness"
	if code == http.StatusNotFound {
		probe = "/healthz"
		if code, hb, r = get(probe, false); r != nil {
			return *r
		}
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Yanıt n8n gibi görünmüyor (HTTP 404): adres n8n'in web adresi olmalı (varsayılan 5678)"}
	case code == http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("n8n hazır değil (%s HTTP 503): veritabanı bağlantısı ya da migration bekleniyor", probe)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("n8n sağlıksız (%s HTTP %d)", probe, code)}
	}
	var hs struct {
		Status string `json:"status"`
	}
	if json.Unmarshal(hb, &hs) != nil || hs.Status != "ok" {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("n8n beklenmeyen yanıt (%s): {\"status\":\"ok\"} bekleniyordu", probe)}
	}
	if c.APIKey == "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("n8n hazır (%s)", probe)}
	}
	since := time.Now().Add(-time.Duration(c.WindowMin) * time.Minute)
	wfs := bsTubes(c.Workflows)
	if len(wfs) == 0 {
		wfs = []string{""}
	}
	failed := 0
	for _, wf := range wfs {
		// Yürütme ucu olmayan kimlikte de 200 ve boş liste döner; iş akışının varlığı ayrıca sorulur.
		// Anahtarın workflow:read kapsamı yoksa (403) bu denetim atlanır.
		if wf != "" {
			code, _, r := get("/api/v1/workflows/"+url.PathEscape(wf), true)
			if r != nil {
				return *r
			}
			if code == http.StatusNotFound {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("n8n iş akışı bulunamadı: %s", wf)}
			}
		}
		cursor := ""
		for page := 0; page < n8nPages; page++ {
			q := url.Values{"status": {"error"}, "limit": {"250"}}
			if wf != "" {
				q.Set("workflowId", wf)
			}
			if cursor != "" {
				q.Set("cursor", cursor)
			}
			code, body, r := get("/api/v1/executions?"+q.Encode(), true)
			if r != nil {
				return *r
			}
			switch {
			case code == http.StatusForbidden:
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "n8n API anahtarının yetkisi yok (HTTP 403): anahtara execution:list ve execution:read kapsamlarını verin"}
			case code == http.StatusUnauthorized:
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("n8n API anahtarı reddedildi (HTTP %d)", code)}
			case code == http.StatusNotFound && wf != "":
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("n8n iş akışı bulunamadı: %s", wf)}
			case code != http.StatusOK:
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: fmt.Sprintf("n8n yürütme listesi alınamadı (HTTP %d): genel API kapalı olabilir (N8N_PUBLIC_API_DISABLED)", code)}
			}
			var p n8nExecutions
			if err := json.Unmarshal(body, &p); err != nil {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "n8n yürütme yanıtı okunamadı"}
			}
			if !jsonHas(body, "data") {
				return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "n8n beklenmeyen yanıt: yürütme listesi (data) yok"}
			}
			n, more := n8nCount(p, since)
			failed += n
			if !more {
				break
			}
			cursor = *p.NextCursor
		}
	}
	ping = time.Since(start).Milliseconds()
	detail := fmt.Sprintf("son %d dk başarısız yürütme %d", c.WindowMin, failed)
	if failed > c.MaxFailed {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("n8n: %s (en çok %d)", detail, c.MaxFailed)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("n8n sağlıklı: %s", detail)}
}
