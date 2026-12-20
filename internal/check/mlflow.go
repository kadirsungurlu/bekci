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

// MLflow izleme sunucusu (varsayılan 5000). Kimliksiz GET /health düz metin "OK"
// döner; 200 değilse ya da gövde OK değilse down. Ardından GET /version okunur
// ve sürüm iletiye yazılır. Kullanıcı adı verilirse (mlflow server
// --app-name basic-auth) Basic kimlik gönderilir ve /version'da kimlik reddi
// down sayılır; kimlik verilmemişse /version hatası yok sayılır. Yönlendirme
// izlenmez.

type MLflowConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:5000
	Username  string `json:"username,omitempty"`
	Password  string `json:"password,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type mlflowChecker struct{}

func init() { Register("mlflow", mlflowChecker{}) }

var mlflowVersionRe = regexp.MustCompile(`^[0-9][0-9A-Za-z.+\-]{0,39}$`)

func (mlflowChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MLflowConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("MLflow adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("MLflow adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 256 || strings.ContainsAny(c.Username, ":\r\n") {
		return nil, invalid("MLflow kullanıcı adı geçersiz")
	}
	if len(c.Password) > 1024 || strings.ContainsAny(c.Password, "\r\n") {
		return nil, invalid("MLflow parolası geçersiz")
	}
	if c.Username == "" {
		c.Password = ""
	}
	return encode(c), nil
}

func (mlflowChecker) Target(raw json.RawMessage) string {
	var c MLflowConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (mlflowChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MLflowConfig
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
		if c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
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

	code, body, err := get("/health")
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	text := truncate(strings.TrimSpace(string(body)), 80)
	switch {
	case code == http.StatusNotFound:
		return fail("MLflow sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("MLflow yönlendirdi (HTTP %d): adresi denetleyin", code))
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fail(fmt.Sprintf("MLflow kimliği reddedildi (HTTP %d)", code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("MLflow yanıtı HTTP %d", code))
	case !strings.EqualFold(text, "OK"):
		return fail(fmt.Sprintf("MLflow sağlık yanıtı beklenmedik: %s", text))
	}

	code, body, err = get("/version")
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if c.Username != "" && (code == http.StatusUnauthorized || code == http.StatusForbidden) {
		return fail(fmt.Sprintf("MLflow kimliği reddedildi (HTTP %d)", code))
	}
	if v := strings.TrimSpace(string(body)); code == http.StatusOK && mlflowVersionRe.MatchString(v) {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("MLflow sağlıklı (sürüm %s)", v)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "MLflow")}
}
