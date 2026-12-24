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
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Hasura GraphQL Engine (varsayılan 8080). Kimliksiz GET /healthz: 200 "OK"
// sağlıklı; 200 "WARN: inconsistent objects in schema" meta veri tutarsız
// ama hizmet veriyor (çalışıyor, iletide uyarı); 500 "ERROR" veritabanı ya da
// meta veri sorunu (down). strict açıkken ?strict=true gönderilir ve tutarsız
// meta veri 500 döner (down). Ardından kimliksiz GET /v1/version okunur ve
// sürüm iletiye yazılır; okunamazsa yok sayılır. Yönlendirme izlenmez.

type HasuraConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8080
	Strict    bool   `json:"strict,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type hasuraChecker struct{}

func init() { Register("hasura", hasuraChecker{}) }

var hasuraVersionRe = regexp.MustCompile(`^v?[0-9][0-9A-Za-z.+\-]{0,39}$`)

func (hasuraChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c HasuraConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "console", "healthz", "v1", "v1alpha1", "v2")
	if c.URL == "" {
		return nil, invalid("Hasura adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Hasura adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (hasuraChecker) Target(raw json.RawMessage) string {
	var c HasuraConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (hasuraChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c HasuraConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		return resp.StatusCode, body, nil
	}
	fail := func(msg string) Result {
		return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: msg}
	}

	path := "/healthz"
	if c.Strict {
		path += "?strict=true"
	}
	code, body, err := get(path)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	text := truncate(strings.TrimSpace(string(body)), 80)
	upper := strings.ToUpper(text)
	warn := false
	switch {
	case code == http.StatusNotFound:
		return fail("Hasura sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Hasura yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK && strings.Contains(upper, "INCONSISTENT"):
		return fail("Hasura meta verisi tutarsız")
	case code != http.StatusOK && text != "":
		return fail(fmt.Sprintf("Hasura sağlıksız (HTTP %d): %s", code, text))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Hasura yanıtı HTTP %d", code))
	case strings.HasPrefix(upper, "WARN"):
		warn = true
	case upper != "OK":
		return fail(fmt.Sprintf("Hasura sağlık yanıtı beklenmedik: %s", text))
	}

	ver := ""
	if code, body, err := get("/v1/version"); err == nil && code == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &v) == nil && hasuraVersionRe.MatchString(v.Version) {
			ver = v.Version
		}
	}
	switch {
	case warn && ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Hasura çalışıyor, meta veri tutarsız (sürüm %s)", ver)}
	case warn:
		return Result{Up: true, PingMs: ping, Message: "Hasura çalışıyor, meta veri tutarsız"}
	case ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Hasura sağlıklı (sürüm %s)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "Hasura")}
}
