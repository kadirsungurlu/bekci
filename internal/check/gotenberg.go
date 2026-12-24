package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Gotenberg (belge -> PDF dönüştürme API'si). Kimliksiz GET /health:
// {"status":"up","details":{"chromium":{"status":"up","timestamp":"..."},
// "libreoffice":{"status":"up",...}}}; bir bileşen düşükse Gotenberg HTTP 503,
// status "down" ve bileşende "status":"down" (+ "error") döner. status up değilse,
// bir bileşen up değilse ya da yanıt 200 değilse çalışmıyor sayılır; düşen bileşenler
// iletiye yazılır. Sağlıklıyken GET /version (düz metin) sürümü iletiye eklenir.
// API_ENABLE_BASIC_AUTH açıksa isteğe bağlı Basic kimlik iki isteğe de gönderilir;
// /health o zaman da kimliksizdir, yanlış parola yalnız /version 401 yanıtından anlaşılır.
// Alt yolda (API_ROOT_PATH) yayınlanıyorsa yol adrese yazılır. Yönlendirme izlenmez.

type GotenbergConfig struct {
	URL       string `json:"url"` // ör. http://gotenberg:3000
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type gotenbergChecker struct{}

func init() { Register("gotenberg", gotenbergChecker{}) }

func (gotenbergChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c GotenbergConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(c.URL, "/health", "/version")
	c.Username = strings.TrimSpace(c.Username)
	if c.URL == "" {
		return nil, invalid("Gotenberg adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Gotenberg adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	if strings.ContainsAny(c.Username, ": \t") || len(c.Username) > 256 {
		return nil, invalid("Gotenberg kullanıcı adı boşluk ve iki nokta içermemeli")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (gotenbergChecker) Target(raw json.RawMessage) string {
	var c GotenbergConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (gotenbergChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c GotenbergConfig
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
	get := func(path, accept string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", accept)
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 32*1024))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, body, err := get("/health", "application/json")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	const rejected = "Gotenberg kimliği reddetti (HTTP 401): API_ENABLE_BASIC_AUTH açıksa kullanıcı adı ve parola girin"
	switch {
	case code == http.StatusUnauthorized:
		return fail(rejected)
	case code == http.StatusNotFound:
		return fail("Gotenberg sağlık ucu bulunamadı (HTTP 404): adresi ve API_ROOT_PATH yolunu denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Gotenberg yönlendirdi (HTTP %d): adresi denetleyin", code))
	}
	clip := func(s string) string {
		s = strings.Join(strings.Fields(s), " ")
		if len(s) > 60 {
			s = s[:60] + "..."
		}
		return s
	}
	var st struct {
		Status  *string `json:"status"`
		Details map[string]struct {
			Status string `json:"status"`
			Error  string `json:"error"`
		} `json:"details"`
	}
	if json.Unmarshal(body, &st) != nil || st.Status == nil {
		if code != http.StatusOK {
			return fail(fmt.Sprintf("Gotenberg yanıtı HTTP %d", code))
		}
		return fail("Gotenberg sağlık yanıtı okunamadı: adres Gotenberg değil olabilir")
	}
	names := make([]string, 0, len(st.Details))
	for n := range st.Details {
		names = append(names, n)
	}
	sort.Strings(names)
	var bad []string
	for _, n := range names {
		d := st.Details[n]
		if strings.EqualFold(strings.TrimSpace(d.Status), "up") {
			continue
		}
		s := clip(n) + ": " + clip(d.Status)
		if e := clip(d.Error); e != "" {
			s += " (" + e + ")"
		}
		bad = append(bad, s)
	}
	switch {
	case len(bad) > 0:
		return fail(fmt.Sprintf("Gotenberg sağlıksız (HTTP %d): %s", code, strings.Join(bad, "; ")))
	case !strings.EqualFold(strings.TrimSpace(*st.Status), "up"):
		return fail(fmt.Sprintf("Gotenberg sağlıksız (HTTP %d): status %s", code, clip(*st.Status)))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Gotenberg yanıtı HTTP %d", code))
	}
	comp := "bileşen yok"
	if len(names) > 0 {
		for i := range names {
			names[i] = clip(names[i])
		}
		comp = strings.Join(names, ", ")
	}
	ver := ""
	vc, vb, err := get("/version", "text/plain")
	if err == nil && vc == http.StatusUnauthorized && c.Username != "" {
		return fail(rejected)
	}
	if err == nil && vc == http.StatusOK {
		v := clip(string(vb))
		if v != "" && !strings.ContainsAny(v, "<{") && len(v) <= 40 {
			ver = v
		}
	}
	if ver != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gotenberg %s sağlıklı (%s)", ver, comp)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Gotenberg sağlıklı (%s)", comp)}
}
