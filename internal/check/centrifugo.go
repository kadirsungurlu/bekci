package check

import (
	"bytes"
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

// Centrifugo izleyicisi. GET /health 200 değilse down (health.enabled
// kapalıysa 404). api_key verilirse sunucu API'sinde POST /api/info
// (X-API-Key ve Authorization: apikey başlıkları) okunur: düğüm sayısı
// min_nodes altına düşerse, toplam istemci max_clients değerini aşarsa
// (0 = kapalı) down. /health yalnız süreci gösterir: Redis kopunca da 200 döner,
// kopuk düğüm yalnız min_nodes ile görülür.

type CentrifugoConfig struct {
	URL        string `json:"url"` // ör. http://10.0.0.5:8000
	APIKey     string `json:"api_key,omitempty"`
	MinNodes   int    `json:"min_nodes,omitempty"`
	MaxClients int    `json:"max_clients,omitempty"`
	IgnoreTLS  bool   `json:"ignore_tls"`
}

// centrifugoNoKey: sınırlar yalnız /api/info ile sınanır; anahtarsız kaydedilirse
// hiç bakılmadan yeşil görünürdü. min_nodes 1 form varsayılanıdır, /health yeter.
const centrifugoNoKey = "Centrifugo düğüm ve istemci sınırı için API anahtarı gerekli"

func (c CentrifugoConfig) keyMissing() bool {
	return c.APIKey == "" && (c.MinNodes > 1 || c.MaxClients > 0)
}

type centrifugoChecker struct{}

func init() { Register("centrifugo", centrifugoChecker{}) }

func (centrifugoChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c CentrifugoConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Centrifugo adresi gerekli")
	}
	c.URL = panoAdresi(c.URL) // yönetim arayüzü kökte: /#/status
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Centrifugo adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MinNodes < 0 || c.MinNodes > 10000 || c.MaxClients < 0 || c.MaxClients > 100000000 {
		return nil, invalid("Centrifugo sınırları geçersiz")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("Centrifugo API anahtarı geçersiz")
	}
	if c.keyMissing() {
		return nil, invalid(centrifugoNoKey)
	}
	return encode(c), nil
}

func (centrifugoChecker) Target(raw json.RawMessage) string {
	var c CentrifugoConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type centrifugoNode struct {
	Name       string `json:"name"`
	Version    string `json:"version"`
	NumClients int    `json:"num_clients"`
}

type centrifugoInfo struct {
	Result *struct {
		Nodes []centrifugoNode `json:"nodes"`
	} `json:"result"`
	Error *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

// centrifugoVerdict düğüm listesini değerlendirir (saf).
func centrifugoVerdict(c CentrifugoConfig, nodes []centrifugoNode) (bool, string) {
	ver, clients := "", 0
	for _, n := range nodes {
		if ver == "" && n.Version != "" {
			ver = n.Version
		}
		clients += n.NumClients
	}
	if ver == "" {
		ver = "?"
	}
	var bad []string
	if len(nodes) < c.MinNodes {
		bad = append(bad, fmt.Sprintf("düğüm %d (en az %d)", len(nodes), c.MinNodes))
	}
	if c.MaxClients > 0 && clients > c.MaxClients {
		bad = append(bad, fmt.Sprintf("istemci %d (en çok %d)", clients, c.MaxClients))
	}
	if len(bad) > 0 {
		return false, "Centrifugo " + ver + ": " + strings.Join(bad, "; ")
	}
	return true, fmt.Sprintf("Centrifugo %s: düğüm %d, istemci %d", ver, len(nodes), clients)
}

func (centrifugoChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c CentrifugoConfig
	json.Unmarshal(raw, &c)
	if c.keyMissing() {
		return down(centrifugoNoKey)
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
	start := time.Now()
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	do := func(method, path string, body []byte) ([]byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, bytes.NewReader(body))
		if err != nil {
			r := down(err.Error())
			return nil, &r
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
			req.Header.Set("X-API-Key", c.APIKey)
			req.Header.Set("Authorization", "apikey "+c.APIKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return nil, &r
		}
		switch code := resp.StatusCode; {
		case code == http.StatusNotFound && body == nil:
			r := fail("Centrifugo /health bulunamadı (HTTP 404): health.enabled açık olmalı, iç port (internal_port) kullanılıyorsa o adres verilmeli")
			return nil, &r
		case code == http.StatusNotFound:
			r := fail("Centrifugo /api/info bulunamadı (HTTP 404): sunucu API'si (http_api) kapalı ya da başka portta")
			return nil, &r
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Centrifugo erişimi reddetti (HTTP %d): API anahtarını (http_api.key) denetleyin", code))
			return nil, &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Centrifugo yönlendirdi (HTTP %d): adresi denetleyin", code))
			return nil, &r
		case code != http.StatusOK:
			r := fail(fmt.Sprintf("Centrifugo yanıtı HTTP %d", code))
			return nil, &r
		}
		return b, nil
	}
	if _, r := do(http.MethodGet, "/health", nil); r != nil {
		return *r
	}
	if c.APIKey == "" {
		return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: "Centrifugo sağlıklı"}
	}
	b, r := do(http.MethodPost, "/api/info", []byte("{}"))
	if r != nil {
		return *r
	}
	var info centrifugoInfo
	if json.Unmarshal(b, &info) != nil {
		return fail("Centrifugo yanıtı okunamadı")
	}
	if info.Error != nil {
		return fail(fmt.Sprintf("Centrifugo API hatası %d: %s", info.Error.Code, info.Error.Message))
	}
	if info.Result == nil {
		return fail("Centrifugo yanıtı okunamadı")
	}
	up, msg := centrifugoVerdict(c, info.Result.Nodes)
	return Result{Up: up, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
