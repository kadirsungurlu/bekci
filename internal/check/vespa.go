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

// Vespa izleyicisi. Container düğümünde (varsayılan 8080) GET /state/v1/health
// okunur; status.code "up" değilse (initializing, down) down. config_url
// girilirse config sunucusunda (varsayılan 19071) aynı uç da denetlenir.
// Vespa'nın bu uçlarda kimliği yok; ters vekil için isteğe bağlı Bearer.

type VespaConfig struct {
	URL       string `json:"url"`                  // ör. http://10.0.0.5:8080
	ConfigURL string `json:"config_url,omitempty"` // ör. http://10.0.0.5:19071
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type vespaChecker struct{}

func init() { Register("vespa", vespaChecker{}) }

func vespaURLValid(s string) bool {
	u, err := url.Parse(s)
	return err == nil && (u.Scheme == "http" || u.Scheme == "https") && u.Host != "" && u.RawQuery == "" && u.Fragment == "" && u.User == nil
}

func (vespaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c VespaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Vespa adresi gerekli")
	}
	if !vespaURLValid(c.URL) {
		return nil, invalid("Vespa adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.ConfigURL = strings.TrimRight(strings.TrimSpace(c.ConfigURL), "/")
	if c.ConfigURL != "" && !vespaURLValid(c.ConfigURL) {
		return nil, invalid("Vespa config sunucusu adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Vespa belirteci geçersiz")
	}
	return encode(c), nil
}

func (vespaChecker) Target(raw json.RawMessage) string {
	var c VespaConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type vespaHealth struct {
	Status *struct {
		Code    string `json:"code"`
		Message string `json:"message"`
	} `json:"status"`
}

// vespaVerdict tek bir düğümün sağlık yanıtını değerlendirir (saf). who
// iletide düğümü adlandırır ("Vespa" ya da "Vespa config sunucusu").
// Boş dizge = sağlıklı.
func vespaVerdict(who string, code int, body []byte) string {
	switch {
	case code == http.StatusUnauthorized || code == http.StatusForbidden:
		return fmt.Sprintf("%s kimlik reddedildi (HTTP %d)", who, code)
	case code == http.StatusNotFound:
		return fmt.Sprintf("%s sağlık ucu bulunamadı (HTTP 404): adresi denetleyin", who)
	case code >= 300 && code < 400:
		return fmt.Sprintf("%s yönlendirdi (HTTP %d): adresi denetleyin", who, code)
	}
	var h vespaHealth
	if err := json.Unmarshal(body, &h); err != nil || h.Status == nil || h.Status.Code == "" {
		if code != http.StatusOK {
			return fmt.Sprintf("%s yanıtı HTTP %d", who, code)
		}
		return fmt.Sprintf("%s sağlık yanıtı okunamadı", who)
	}
	if st := strings.ToLower(h.Status.Code); st != "up" {
		msg := fmt.Sprintf("%s durumu %s", who, truncate(st, 40))
		if m := strings.TrimSpace(h.Status.Message); m != "" {
			msg += ": " + truncate(m, 200)
		}
		return msg
	}
	if code != http.StatusOK {
		return fmt.Sprintf("%s yanıtı HTTP %d", who, code)
	}
	return ""
}

func (vespaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c VespaConfig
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
	get := func(base string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+"/state/v1/health", nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
		return resp.StatusCode, b, err
	}
	fail := func(err error) Result {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	code, body, err := get(c.URL)
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	if m := vespaVerdict("Vespa", code, body); m != "" {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	if c.ConfigURL == "" {
		return Result{Up: true, PingMs: ping, Message: "Vespa çalışıyor"}
	}
	code, body, err = get(c.ConfigURL)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.Message = "Vespa config sunucusu: " + r.Message
		r.PingMs = ping
		return r
	}
	if m := vespaVerdict("Vespa config sunucusu", code, body); m != "" {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	return Result{Up: true, PingMs: ping, Message: "Vespa ve config sunucusu çalışıyor"}
}
