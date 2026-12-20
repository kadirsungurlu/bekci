package check

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Cloudflare Tunnel bağlayıcısı (cloudflared). Metrik adresinde (--metrics, ör.
// 127.0.0.1:2000) kimliksiz GET /ready: {"status":200,"readyConnections":4,"connectorId":"..."};
// bağlantı yoksa HTTP 503 ve readyConnections 0. readyConnections < min_connections
// çalışmıyor sayılır; ha_connections'tan (varsayılan 4) az ise iletiye yazılır,
// partial_down açıksa çalışmıyor. Sağlıklıyken /metrics build_info satırından sürüm
// iletiye eklenir. Yönlendirme izlenmez.

type CloudflaredConfig struct {
	URL            string `json:"url"` // ör. http://127.0.0.1:2000
	MinConnections int    `json:"min_connections"`
	HAConnections  int    `json:"ha_connections"`
	PartialDown    bool   `json:"partial_down"`
	IgnoreTLS      bool   `json:"ignore_tls"`
}

type cloudflaredChecker struct{}

func init() { Register("cloudflared", cloudflaredChecker{}) }

func (cloudflaredChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CloudflaredConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.URL = strings.TrimSuffix(c.URL, "/ready")
	c.URL = strings.TrimSuffix(c.URL, "/metrics")
	if c.URL == "" {
		return nil, invalid("cloudflared metrik adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("cloudflared adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.HAConnections == 0 {
		c.HAConnections = 4
	}
	if c.MinConnections == 0 {
		c.MinConnections = 1
	}
	if c.HAConnections < 1 || c.HAConnections > 16 {
		return nil, invalid("Beklenen bağlantı sayısı 1 ile 16 arasında olmalı")
	}
	if c.MinConnections < 1 || c.MinConnections > c.HAConnections {
		return nil, invalid("En az bağlantı sayısı 1 ile beklenen bağlantı sayısı arasında olmalı")
	}
	return encode(c), nil
}

func (cloudflaredChecker) Target(raw json.RawMessage) string {
	var c CloudflaredConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

var cloudflaredVersionRe = regexp.MustCompile(`[{,]version="([^"]{1,40})"`)

func (cloudflaredChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CloudflaredConfig
	json.Unmarshal(raw, &c)
	if c.HAConnections < 1 {
		c.HAConnections = 4
	}
	if c.MinConnections < 1 {
		c.MinConnections = 1
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/ready", 64*1024)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("cloudflared /ready ucu bulunamadı (HTTP 404): metrik adresini denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("cloudflared yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK && code != http.StatusServiceUnavailable:
		return fail(fmt.Sprintf("cloudflared yanıtı HTTP %d", code))
	}
	var st struct {
		Status    int    `json:"status"`
		Ready     *int   `json:"readyConnections"`
		Connector string `json:"connectorId"`
	}
	if json.Unmarshal(body, &st) != nil || st.Ready == nil {
		return fail("cloudflared /ready yanıtı okunamadı: adres cloudflared metrik adresi değil olabilir")
	}
	ready := *st.Ready
	conn := ""
	if id := strings.TrimSpace(st.Connector); id != "" {
		if len(id) > 8 {
			id = id[:8]
		}
		conn = " (bağlayıcı " + id + ")"
	}
	if ready < c.MinConnections {
		return fail(fmt.Sprintf("cloudflared hazır tünel bağlantısı %d, en az %d gerekli%s", ready, c.MinConnections, conn))
	}
	if ready < c.HAConnections && c.PartialDown {
		return fail(fmt.Sprintf("cloudflared tünel bağlantısı eksik: %d/%d hazır%s", ready, c.HAConnections, conn))
	}
	name := "cloudflared"
	if mc, mb, err := get("/metrics", 2<<20); err == nil && mc == http.StatusOK {
		sc := bufio.NewScanner(bytes.NewReader(mb))
		sc.Buffer(make([]byte, 64*1024), 64*1024)
		for sc.Scan() {
			line := sc.Text()
			if strings.HasPrefix(line, "build_info{") {
				if m := cloudflaredVersionRe.FindStringSubmatch(line); m != nil {
					name += " " + m[1]
				}
				break
			}
		}
	}
	if ready < c.HAConnections {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: tünel bağlantısı eksik, %d/%d hazır%s", name, ready, c.HAConnections, conn)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s: %d tünel bağlantısı hazır%s", name, ready, conn)}
}
