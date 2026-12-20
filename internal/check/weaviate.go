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

// Weaviate vektör veritabanı izleyicisi. GET /v1/.well-known/ready 200/204
// değilse down (503 = hazır değil). Ardından /v1/nodes okunur: HEALTHY
// olmayan düğüm (INDEXING sayılmaz) max_unhealthy sınırını aşarsa, düğüm
// sayısı min_nodes altındaysa down. check_shards açıksa ?output=verbose ile
// READONLY parça (disk eşiği aşılınca Weaviate yazmayı kapatır) down sayılır.
// API anahtarı varsa "Authorization: Bearer" ile gönderilir.

type WeaviateConfig struct {
	URL          string `json:"url"` // ör. http://10.0.0.5:8080
	APIKey       string `json:"api_key,omitempty"`
	MinNodes     int    `json:"min_nodes"`     // 0 = denetlenmez
	MaxUnhealthy int    `json:"max_unhealthy"` // 0 = hiçbiri
	CheckShards  bool   `json:"check_shards"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

type weaviateChecker struct{}

func init() { Register("weaviate", weaviateChecker{}) }

func (weaviateChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c WeaviateConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if strings.TrimSpace(c.URL) == "" {
		return nil, invalid("Weaviate adresi gerekli")
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Weaviate adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if c.MinNodes < 0 || c.MinNodes > 1000 {
		return nil, invalid("En az düğüm sayısı 0-1000 olmalı")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 1000 {
		return nil, invalid("En çok sağlıksız düğüm 0-1000 olmalı")
	}
	c.APIKey = strings.TrimSpace(c.APIKey)
	if len(c.APIKey) > 4096 || strings.ContainsAny(c.APIKey, "\r\n") {
		return nil, invalid("Weaviate API anahtarı geçersiz")
	}
	return encode(c), nil
}

func (weaviateChecker) Target(raw json.RawMessage) string {
	var c WeaviateConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type weaviateNodes struct {
	Nodes []struct {
		Name   string `json:"name"`
		Status string `json:"status"`
		Shards []struct {
			Name   string `json:"name"`
			Class  string `json:"class"`
			Status string `json:"vectorIndexingStatus"`
		} `json:"shards"`
	} `json:"nodes"`
}

// weaviateVerdict /v1/nodes yanıtını değerlendirir (saf).
func weaviateVerdict(c WeaviateConfig, n weaviateNodes) (bool, string) {
	var bad, ro []string
	for _, nd := range n.Nodes {
		switch nd.Status {
		case "HEALTHY", "INDEXING":
		default:
			bad = append(bad, fmt.Sprintf("%s %s", nd.Name, nd.Status))
		}
		if c.CheckShards {
			for _, s := range nd.Shards {
				if strings.EqualFold(s.Status, "READONLY") {
					ro = append(ro, fmt.Sprintf("%s/%s@%s", s.Class, s.Name, nd.Name))
				}
			}
		}
	}
	short := func(l []string) string {
		if len(l) > 5 {
			l = append(l[:5:5], fmt.Sprintf("+%d", len(l)-5))
		}
		return strings.Join(l, ", ")
	}
	if len(n.Nodes) == 0 {
		return false, "Weaviate düğüm listesi boş"
	}
	if len(bad) > c.MaxUnhealthy {
		return false, fmt.Sprintf("Weaviate sağlıksız düğüm %d (en çok %d): %s", len(bad), c.MaxUnhealthy, short(bad))
	}
	if c.MinNodes > 0 && len(n.Nodes) < c.MinNodes {
		return false, fmt.Sprintf("Weaviate düğüm sayısı %d, en az %d", len(n.Nodes), c.MinNodes)
	}
	if len(ro) > 0 {
		return false, fmt.Sprintf("Weaviate salt okunur parça %d: %s", len(ro), short(ro))
	}
	if len(bad) > 0 {
		return true, fmt.Sprintf("Weaviate hazır: %d düğüm, sağlıksız %d", len(n.Nodes), len(bad))
	}
	return true, fmt.Sprintf("Weaviate hazır: %d düğüm sağlıklı", len(n.Nodes))
}

func (weaviateChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c WeaviateConfig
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
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}
	get := func(path string) (int, []byte, *Result) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			r := down(err.Error())
			return 0, nil, &r
		}
		if c.APIKey != "" {
			req.Header.Set("Authorization", "Bearer "+c.APIKey)
		}
		resp, err := client.Do(req)
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			r := fail(describeErr(ctx, err))
			return 0, nil, &r
		}
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			r := fail(fmt.Sprintf("Weaviate erişimi reddetti (HTTP %d): API anahtarını denetleyin", code))
			return 0, nil, &r
		case code >= 300 && code < 400:
			r := fail(fmt.Sprintf("Weaviate yönlendirdi (HTTP %d): adresi denetleyin", code))
			return 0, nil, &r
		}
		return code, b, nil
	}
	code, _, r := get("/v1/.well-known/ready")
	if r != nil {
		return *r
	}
	switch {
	case code == http.StatusServiceUnavailable:
		return fail("Weaviate hazır değil (HTTP 503)")
	case code == http.StatusNotFound:
		return fail("Weaviate /v1/.well-known/ready bulunamadı (HTTP 404): REST portunu (varsayılan 8080) denetleyin")
	case code != http.StatusOK && code != http.StatusNoContent:
		return fail(fmt.Sprintf("Weaviate yanıtı HTTP %d", code))
	}
	path := "/v1/nodes"
	if c.CheckShards {
		path += "?output=verbose"
	}
	code, body, r := get(path)
	if r != nil {
		return *r
	}
	if code != http.StatusOK {
		return fail(fmt.Sprintf("Weaviate /v1/nodes yanıtı HTTP %d", code))
	}
	var n weaviateNodes
	if json.Unmarshal(body, &n) != nil {
		return fail("Weaviate düğüm durumu okunamadı")
	}
	ok, msg := weaviateVerdict(c, n)
	if !ok {
		return fail(msg)
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}
