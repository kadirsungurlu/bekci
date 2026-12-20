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

// Chatwoot (müşteri destek). Kimliksiz GET /api: {"version":"..","queue_services":"ok","data_services":"ok"};
// queue_services Redis, data_services PostgreSQL; "ok" değilse down, sürüm iletiye yazılır.
// Alt yolda yayınlanıyorsa yol adrese yazılır. Yönlendirme izlenmez.

type ChatwootConfig struct {
	URL       string `json:"url"` // ör. https://destek.ornek.com
	IgnoreTLS bool   `json:"ignore_tls"`
}

type chatwootChecker struct{}

func init() { Register("chatwoot", chatwootChecker{}) }

func (chatwootChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ChatwootConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Chatwoot adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Chatwoot adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (chatwootChecker) Target(raw json.RawMessage) string {
	var c ChatwootConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (chatwootChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ChatwootConfig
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
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+"/api", nil)
	if err != nil {
		return down(err.Error())
	}
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
	code := resp.StatusCode
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	switch {
	case code == http.StatusNotFound:
		return fail("Chatwoot durum ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Chatwoot yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	var st struct {
		Version string  `json:"version"`
		Queue   *string `json:"queue_services"`
		Data    *string `json:"data_services"`
	}
	if json.Unmarshal(body, &st) != nil || (st.Queue == nil && st.Data == nil) {
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Chatwoot yanıtı HTTP %d", code))
		}
		return fail("Chatwoot durum yanıtı okunamadı: adres Chatwoot değil olabilir")
	}
	// queue_services = Redis, data_services = PostgreSQL; sağlıklıysa "ok".
	var bad []string
	if st.Queue == nil || *st.Queue != "ok" {
		bad = append(bad, "queue_services (Redis)")
	}
	if st.Data == nil || *st.Data != "ok" {
		bad = append(bad, "data_services (PostgreSQL)")
	}
	ver := strings.TrimSpace(st.Version)
	if len(ver) > 40 {
		ver = ver[:40]
	}
	switch {
	case len(bad) > 0:
		return fail(fmt.Sprintf("Chatwoot sağlıksız (HTTP %d): %s", code, strings.Join(bad, ", ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Chatwoot yanıtı HTTP %d", code))
	case ver != "":
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Chatwoot %s sağlıklı (kuyruk, veri)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: "Chatwoot sağlıklı (kuyruk, veri)"}
}
