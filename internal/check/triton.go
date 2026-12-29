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

// NVIDIA Triton Inference Server izleyicisi (KServe v2 HTTP, varsayılan 8000).
// GET /v2/health/ready 200 değilse down (hazır değilse Triton 400 verir).
// model girilirse GET /v2/models/{ad}[/versions/{sürüm}]/ready 200 değilse
// down. Sürüm bilgisi GET /v2 (sunucu metaverisi) iletiye eklenir; okunamazsa
// yok sayılır. Kimlik: isteğe bağlı Bearer (Triton önündeki vekil için).

type TritonConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8000
	Model     string `json:"model,omitempty"`
	Version   string `json:"version,omitempty"`
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type tritonChecker struct{}

func init() { Register("triton", tritonChecker{}) }

var tritonVersionRe = regexp.MustCompile(`^[0-9]{1,9}$`)

func (tritonChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c TritonConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Kopyalanan API adresi (/v2, /v2/health/ready, /v2/models/x) köke iner.
	c.URL = panoKoku(c.URL, "v2")
	if c.URL == "" {
		return nil, invalid("Triton adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Triton adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Model = strings.TrimSpace(c.Model)
	if len(c.Model) > 256 || strings.ContainsAny(c.Model, "\r\n/?#") {
		return nil, invalid("Model adı geçersiz: %s", truncate(c.Model, 60))
	}
	c.Version = strings.TrimSpace(c.Version)
	if c.Version != "" {
		if c.Model == "" {
			return nil, invalid("Model sürümü için model adı gerekli")
		}
		if !tritonVersionRe.MatchString(c.Version) {
			return nil, invalid("Model sürümü pozitif bir sayı olmalı")
		}
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Triton belirteci geçersiz")
	}
	return encode(c), nil
}

func (tritonChecker) Target(raw json.RawMessage) string {
	var c TritonConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (tritonChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c TritonConfig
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
	get := func(path string, limit int64) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, limit))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	httpMsg := func(code int) string {
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return fmt.Sprintf("Triton kimlik reddedildi (HTTP %d)", code)
		case code == http.StatusNotFound:
			return "Triton ucu bulunamadı (HTTP 404): adresi denetleyin"
		case code >= 300 && code < 400:
			return fmt.Sprintf("Triton yönlendirdi (HTTP %d): adresi denetleyin", code)
		}
		return fmt.Sprintf("Triton yanıtı HTTP %d", code)
	}

	code, hb, err := get("/v2/health/ready", 64*1024)
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	switch {
	case code == http.StatusBadRequest || code == http.StatusServiceUnavailable:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Triton hazır değil (HTTP %d)", code)}
	case code != http.StatusOK:
		return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
	case htmlPage(hb):
		return Result{Up: false, PingMs: ping, Message: htmlPageMsg("Triton")}
	}
	if c.Model != "" {
		p := "/v2/models/" + url.PathEscape(c.Model)
		name := c.Model
		if c.Version != "" {
			p += "/versions/" + c.Version
			name += " v" + c.Version
		}
		code, _, err := get(p+"/ready", 64*1024)
		if err != nil {
			return fail(err)
		}
		switch {
		case code == http.StatusBadRequest || code == http.StatusNotFound || code == http.StatusServiceUnavailable:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Triton modeli hazır değil: %s (HTTP %d)", truncate(name, 100), code)}
		case code != http.StatusOK:
			return Result{Up: false, PingMs: ping, Message: httpMsg(code)}
		}
	}
	ver, srv := "", ""
	if code, body, err := get("/v2", 64*1024); err == nil && code == http.StatusOK {
		var m struct {
			Name    string `json:"name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &m) == nil {
			ver = truncate(strings.TrimSpace(m.Version), 40)
			srv = truncate(strings.TrimSpace(m.Name), 40)
		}
	}
	// Aynı V2 protokolünü konuşan başka sunucu (MLServer, KServe): adını yaz.
	if ver != "" && srv != "" && !strings.EqualFold(srv, "triton") {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Triton uyumlu sunucu hazır (%s %s)", srv, ver)}
	}
	if ver != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Triton hazır (sürüm %s)", ver)}
	}
	return Result{Up: true, PingMs: ping, Message: "Triton hazır"}
}
