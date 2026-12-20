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

// Gotify sunucusu (bildirim). Kimliksiz GET /health:
// {"health":"green","database":"green"}; veritabanına ulaşılamazsa Gotify HTTP 500 ve
// database "red" döner. health ya da database green değilse çalışmıyor sayılır.
// Sağlıklıyken kimliksiz GET /version sürümü iletiye yazılır (okunamazsa atlanır).
// Alt yolda yayınlanıyorsa yol adrese yazılır. Yönlendirme izlenmez.

type GotifyConfig struct {
	URL       string `json:"url"` // ör. https://gotify.ornek.com
	IgnoreTLS bool   `json:"ignore_tls"`
}

type gotifyChecker struct{}

func init() { Register("gotify", gotifyChecker{}) }

func (gotifyChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GotifyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Gotify adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Gotify adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (gotifyChecker) Target(raw json.RawMessage) string {
	var c GotifyConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (gotifyChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GotifyConfig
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
	get := func(path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 16*1024))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/health")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	switch {
	case code == http.StatusNotFound:
		return fail("Gotify sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Gotify yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	var st struct {
		Health   *string `json:"health"`
		Database *string `json:"database"`
	}
	if json.Unmarshal(body, &st) != nil || st.Health == nil || st.Database == nil {
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Gotify yanıtı HTTP %d", code))
		}
		return fail("Gotify sağlık yanıtı okunamadı: adres Gotify değil olabilir")
	}
	clip := func(s string) string {
		s = strings.TrimSpace(s)
		if len(s) > 40 {
			s = s[:40] + "..."
		}
		return s
	}
	var bad []string
	if !strings.EqualFold(strings.TrimSpace(*st.Health), "green") {
		bad = append(bad, "health: "+clip(*st.Health))
	}
	if !strings.EqualFold(strings.TrimSpace(*st.Database), "green") {
		bad = append(bad, "database: "+clip(*st.Database))
	}
	switch {
	case len(bad) > 0:
		return fail(fmt.Sprintf("Gotify sağlıksız (HTTP %d): %s", code, strings.Join(bad, "; ")))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Gotify yanıtı HTTP %d", code))
	}
	ver := ""
	if vc, vb, err := get("/version"); err == nil && vc == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(vb, &v) == nil {
			ver = clip(v.Version)
		}
	}
	if ver != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gotify %s sağlıklı (veritabanı)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: "Gotify sağlıklı (veritabanı)"}
}
