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

// MinIO küme sağlığı izleyicisi: kimliksiz sağlık uçları okunur.
//   - cluster: /minio/health/cluster, yazma çoğunluğu yoksa 503
//     (maintenance açıkken ?maintenance=true: bu düğüm bakıma alınırsa
//     çoğunluk kaybolacaksa 412)
//   - read:    /minio/health/cluster/read, okuma çoğunluğu yoksa 503
//   - live:    /minio/health/live, yalnız süreç ayakta mı
// X-Minio-Write-Quorum başlığı varsa iletide gösterilir.

type MinIOConfig struct {
	URL         string `json:"url"`            // ör. https://minio.example.com:9000
	Mode        string `json:"mode,omitempty"` // cluster (varsayılan), read, live
	Maintenance bool   `json:"maintenance"`    // yalnız cluster
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type minioChecker struct{}

func init() { Register("minio", minioChecker{}) }

func (minioChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MinIOConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("MinIO adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("MinIO adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("MinIO adresinde sorgu ya da kimlik olmamalı")
	}
	switch c.Mode {
	case "":
		c.Mode = "cluster"
	case "cluster", "read", "live":
	default:
		return nil, invalid("Geçersiz MinIO denetim kipi")
	}
	if c.Mode != "cluster" {
		c.Maintenance = false
	}
	return encode(c), nil
}

func (minioChecker) Target(raw json.RawMessage) string {
	var c MinIOConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func minioPath(c MinIOConfig) string {
	switch c.Mode {
	case "read":
		return "/minio/health/cluster/read"
	case "live":
		return "/minio/health/live"
	}
	if c.Maintenance {
		return "/minio/health/cluster?maintenance=true"
	}
	return "/minio/health/cluster"
}

func (minioChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MinIOConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+minioPath(c), nil)
	if err != nil {
		return down(err.Error())
	}
	start := time.Now()
	resp, err := client.Do(req)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	b, _ := io.ReadAll(io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
	ping := time.Since(start).Milliseconds()
	if resp.StatusCode == http.StatusOK && htmlPage(b) {
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("MinIO")}
	}
	return minioVerdict(c, resp.StatusCode, resp.Header, ping)
}

// minioVerdict durum kodunu ve başlıkları değerlendirir (saf).
func minioVerdict(c MinIOConfig, code int, h http.Header, ping int64) Result {
	q := strings.TrimSpace(h.Get("X-Minio-Write-Quorum"))
	minio := q != "" || strings.Contains(strings.ToLower(h.Get("Server")), "minio")
	switch {
	case code == http.StatusOK:
		switch c.Mode {
		case "live":
			return Result{Up: true, PingMs: ping, Message: "MinIO ayakta"}
		case "read":
			return Result{Up: true, PingMs: ping, Message: "MinIO sağlıklı: okuma çoğunluğu var"}
		}
		msg := "MinIO sağlıklı: yazma çoğunluğu var"
		if q != "" {
			msg = fmt.Sprintf("MinIO sağlıklı: yazma çoğunluğu var (çoğunluk %s)", q)
		}
		if c.Maintenance {
			msg += "; bu düğüm bakıma alınabilir"
		}
		return Result{Up: true, PingMs: ping, Message: msg}
	case code == http.StatusPreconditionFailed && c.Maintenance:
		return Result{Up: false, PingMs: ping, Message: "MinIO: bu düğüm bakıma alınırsa yazma çoğunluğu kaybolur (HTTP 412)"}
	case code == http.StatusServiceUnavailable && (minio || c.Mode != "live"):
		if c.Mode == "read" {
			return Result{Up: false, PingMs: ping, Message: "MinIO okuma çoğunluğu yok (HTTP 503)"}
		}
		if c.Mode == "live" {
			return Result{Up: false, PingMs: ping, Message: "MinIO ayakta değil (HTTP 503)"}
		}
		if q != "" {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("MinIO yazma çoğunluğu yok (çoğunluk %s, HTTP 503)", q)}
		}
		return Result{Up: false, PingMs: ping, Message: "MinIO yazma çoğunluğu yok (HTTP 503)"}
	}
	return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt MinIO sağlık ucu gibi görünmüyor (HTTP %d)", code)}
}
