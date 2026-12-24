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

// Ory Kratos (genel 4433, yönetim 4434). Kimliksiz GET /health/ready:
// 200 {"status":"ok"} hazır (veritabanı dahil). 503 {"errors":{"database":"..."}}
// ya da (v26) {"error":{"message":"..."}} hazır değil: neden iletiye yazılır
// (genel portta Kratos nedeni gizler, o ileti atlanır), ardından /health/alive ile
// "süreç ayakta ama hazır değil" ayrımı yapılır. Sağlıklıyken /version okunur,
// sürüm iletiye eklenir (okunamazsa yok sayılır). Yönlendirme izlenmez.

type KratosConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:4434
	IgnoreTLS bool   `json:"ignore_tls"`
}

type kratosChecker struct{}

func init() { Register("kratos", kratosChecker{}) }

func (kratosChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KratosConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoKoku(c.URL, "health", "version", "identities", "sessions", "schemas", "self-service")
	if c.URL == "" {
		return nil, invalid("Kratos adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Kratos adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	return encode(c), nil
}

func (kratosChecker) Target(raw json.RawMessage) string {
	var c KratosConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (kratosChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KratosConfig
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
	code, body, err := get("/health/ready")
	ping := time.Since(start).Milliseconds()
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = ping
		return r
	}
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	var h struct {
		Status string                     `json:"status"`
		Errors map[string]json.RawMessage `json:"errors"`
		Error  json.RawMessage            `json:"error"`
	}
	jsonOK := json.Unmarshal(body, &h) == nil
	switch {
	case code == http.StatusNotFound:
		return fail("Kratos sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Kratos yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code != http.StatusOK:
		reason := kratosErrors(h.Errors)
		if reason == "" {
			var e struct {
				Message string `json:"message"`
			}
			if json.Unmarshal(h.Error, &e) == nil && !strings.Contains(e.Message, "obfuscated") {
				reason = truncate(strings.Join(strings.Fields(e.Message), " "), 160)
			}
		}
		alive := ""
		if ac, _, aerr := get("/health/alive"); aerr == nil && ac == http.StatusOK {
			alive = "ayakta"
		}
		switch {
		case reason != "" && alive != "":
			return fail(fmt.Sprintf("Kratos ayakta ama hazır değil (HTTP %d): %s", code, reason))
		case reason != "":
			return fail(fmt.Sprintf("Kratos hazır değil (HTTP %d): %s", code, reason))
		case alive != "":
			return fail(fmt.Sprintf("Kratos ayakta ama hazır değil (HTTP %d)", code))
		}
		return fail(fmt.Sprintf("Kratos yanıtı HTTP %d", code))
	case !jsonOK:
		return fail("Kratos sağlık yanıtı okunamadı: adres Ory Kratos değil olabilir")
	case h.Status != "ok":
		return fail(fmt.Sprintf("Kratos hazır değil: %s", truncate(h.Status, 60)))
	}
	if vc, vb, verr := get("/version"); verr == nil && vc == http.StatusOK {
		var v struct {
			Version string `json:"version"`
		}
		if json.Unmarshal(vb, &v) == nil && strings.TrimSpace(v.Version) != "" {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kratos hazır (sürüm %s)", truncate(strings.TrimSpace(v.Version), 40))}
		}
	}
	return Result{Up: true, PingMs: ping, Message: "Kratos hazır"}
}

// kratosErrors {"database":"..."} gibi hata nesnesini "database: ..." biçimine çevirir.
func kratosErrors(m map[string]json.RawMessage) string {
	if len(m) == 0 {
		return ""
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	parts := make([]string, 0, len(keys))
	for _, k := range keys {
		var s string
		if json.Unmarshal(m[k], &s) == nil && strings.TrimSpace(s) != "" {
			parts = append(parts, k+": "+truncate(strings.TrimSpace(s), 80))
		} else {
			parts = append(parts, k)
		}
		if len(parts) == 3 {
			break
		}
	}
	return strings.Join(parts, "; ")
}
