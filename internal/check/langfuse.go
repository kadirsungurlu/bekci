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

// Langfuse izleyicisi (varsayılan 3000). Kimliksiz GET /api/public/health
// {"status":"OK","version":"..."} döner; 200 değilse ya da status OK değilse
// down. require_db açıksa istek ?failIfDatabaseUnavailable=true ile gider:
// Postgres'e ulaşılamıyorsa Langfuse 503 verir. Uç ClickHouse ve Redis'e bakmaz.
// Yönlendirme izlenmez.

type LangfuseConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:3000
	RequireDB bool   `json:"require_db,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type langfuseChecker struct{}

func init() { Register("langfuse", langfuseChecker{}) }

func (langfuseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LangfuseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "project", "organization", "auth", "api", "setup", "onboarding", "account")
	if c.URL == "" {
		return nil, invalid("Langfuse adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Langfuse adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (langfuseChecker) Target(raw json.RawMessage) string {
	var c LangfuseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// langfuseErr istek hatasını açıklar: require_db açıkken uç veritabanını bekler.
func langfuseErr(ctx context.Context, err error, requireDB bool) string {
	if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
		return "Sunucu HTTPS değil düz HTTP yanıt verdi; adresi http:// ile girin"
	}
	if requireDB && ctx.Err() != nil {
		return "Langfuse sağlık ucu yanıt vermedi (zaman aşımı); veritabanı yanıt vermiyor olabilir"
	}
	return describeErr(ctx, err)
}

func (langfuseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c LangfuseConfig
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
	path := "/api/public/health"
	if c.RequireDB {
		path += "?failIfDatabaseUnavailable=true"
	}
	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
	if err != nil {
		return down(err.Error())
	}
	resp, err := client.Do(req)
	if err != nil {
		r := down(langfuseErr(ctx, err, c.RequireDB))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	ping := time.Since(start).Milliseconds()
	var h struct {
		Status  string `json:"status"`
		Version string `json:"version"`
	}
	parsed := json.Unmarshal(body, &h) == nil
	status := truncate(strings.TrimSpace(h.Status), 80)
	code := resp.StatusCode
	switch {
	case code == http.StatusServiceUnavailable && c.RequireDB:
		return Result{Up: false, PingMs: ping, Message: "Langfuse veritabanına ulaşamıyor (HTTP 503)"}
	case code == http.StatusNotFound:
		return Result{Up: false, PingMs: ping, Message: "Langfuse sağlık ucu bulunamadı (HTTP 404): adresi denetleyin"}
	case code >= 300 && code < 400:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Langfuse yönlendirdi (HTTP %d): adresi denetleyin", code)}
	case code != http.StatusOK && status != "":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Langfuse sağlıksız (HTTP %d): %s", code, status)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Langfuse yanıtı HTTP %d", code)}
	case !parsed:
		return Result{Up: false, PingMs: ping, Message: "Langfuse yanıtı okunamadı"}
	case !strings.EqualFold(status, "OK"):
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Langfuse durumu: %s", status)}
	}
	if v := truncate(strings.TrimSpace(h.Version), 40); v != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Langfuse sağlıklı (sürüm %s)", v)}
	}
	return Result{Up: true, PingMs: ping, Message: "Langfuse sağlıklı"}
}
