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

// PocketBase (varsayılan 8090). Kimliksiz GET /api/health:
// 200 {"code":200,"message":"API is healthy.","data":{}} sağlıklı. 200 değilse,
// gövde JSON değilse ya da gövdedeki code 200 değilse down. Yönetici belirteci
// olmadan sürüm okunamaz; iletiye sağlık iletisi yazılır. Yönlendirme izlenmez.

type PocketBaseConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8090
	IgnoreTLS bool   `json:"ignore_tls"`
}

type pocketbaseChecker struct{}

func init() { Register("pocketbase", pocketbaseChecker{}) }

func (pocketbaseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PocketBaseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/_", "/api/health") // yönetim arayüzü /_/#/...
	if c.URL == "" {
		return nil, invalid("PocketBase adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("PocketBase adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (pocketbaseChecker) Target(raw json.RawMessage) string {
	var c PocketBaseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (pocketbaseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PocketBaseConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api/health", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	var h struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	}
	jsonOK := json.Unmarshal(body, &h) == nil
	msg := truncate(strings.TrimSpace(h.Message), 80)
	code := resp.StatusCode
	switch {
	case code == http.StatusNotFound:
		return fail("PocketBase sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("PocketBase yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK && jsonOK && msg != "":
		return fail(fmt.Sprintf("PocketBase sağlıksız (HTTP %d): %s", code, msg))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("PocketBase yanıtı HTTP %d", code))
	case !jsonOK:
		return fail("PocketBase sağlık yanıtı okunamadı: adres PocketBase değil olabilir")
	case h.Code != http.StatusOK:
		return fail(fmt.Sprintf("PocketBase sağlık kodu %d", h.Code))
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "PocketBase")}
}
