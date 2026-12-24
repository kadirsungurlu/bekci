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
// Container sağlık ucu içerik düğümleri (searchnode, distributor) düşse de
// "up" der (SAĞLAM-42b, Vespa 8 gerçek servis); bu yüzden ardından belge
// okumayan boş bir arama (where false, hits=0) yapılır: arka uç iletişim
// hatası ya da zaman aşımı down. /search/ yoksa (yalnız belge API'li uygulama,
// config sunucusu adresi) ya da kimlik isterse bu adım atlanır.

type VespaConfig struct {
	URL       string `json:"url"`                  // ör. http://10.0.0.5:8080
	ConfigURL string `json:"config_url,omitempty"` // ör. http://10.0.0.5:19071
	Token     string `json:"token,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type vespaChecker struct{}

var vespaYollar = []string{"search", "document", "state", "application", "status.html", "applicationstatus"}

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
	// Tarayıcıdan ya da belgeden kopyalanan adres (/search/?yql=..., /document/v1/...,
	// /state/v1/health, /application/v2/...) köke iner.
	c.URL = panoKoku(c.URL, vespaYollar...)
	if c.URL == "" {
		return nil, invalid("Vespa adresi gerekli")
	}
	if !vespaURLValid(c.URL) {
		return nil, invalid("Vespa adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.ConfigURL = panoKoku(c.ConfigURL, vespaYollar...)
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
	get := func(base, path string) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, base+path, nil)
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
	code, body, err := get(c.URL, "/state/v1/health")
	if err != nil {
		return fail(err)
	}
	ping := time.Since(start).Milliseconds()
	if m := vespaVerdict("Vespa", code, body); m != "" {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	scode, sbody, err := get(c.URL, vespaProbeQuery)
	if err != nil {
		r := down(describeErr(ctx, err))
		r.Message = "Vespa arama denemesi: " + r.Message
		r.PingMs = ping
		return r
	}
	if m := vespaSearchVerdict(scode, sbody); m != "" {
		return Result{Up: false, PingMs: ping, Message: m}
	}
	if scode == http.StatusNotFound {
		// Config sunucusunda da /state/v1/health var ve "up" der; arama ucu
		// olmayan adres config sunucusuysa uygulamayı denetlemiyoruz demektir.
		if tc, tb, err := get(c.URL, "/application/v2/tenant/"); err == nil && tc == http.StatusOK && vespaTenantList(tb) {
			return Result{Up: false, PingMs: ping, Message: "Bu adres Vespa config sunucusu (19071): Vespa adresine container düğümünü (8080) girin, config sunucusu ayrı alana"}
		}
	}
	if c.ConfigURL == "" {
		return Result{Up: true, PingMs: ping, Message: "Vespa çalışıyor"}
	}
	code, body, err = get(c.ConfigURL, "/state/v1/health")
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

// vespaProbeQuery hiçbir belgeyi eşleştirmez ama sorguyu içerik kümelerine
// dağıtır; düşmüş içerik düğümü 503 + errors[code 10] olarak görünür.
const vespaProbeQuery = "/search/?yql=select%20*%20from%20sources%20*%20where%20false&hits=0&timeout=5s"

type vespaSearch struct {
	Root *struct {
		Errors []struct {
			Code    int    `json:"code"`
			Summary string `json:"summary"`
			Source  string `json:"source"`
			Message string `json:"message"`
		} `json:"errors"`
	} `json:"root"`
}

// vespaSearchVerdict boş aramanın yanıtını değerlendirir (saf). Yalnız arka
// uca ulaşılamadığını gösteren hatalar down: 0 hizmette arka uç yok, 10 arka
// uç iletişim hatası, 12 zaman aşımı. Arama ucu olmayan ya da kimlik isteyen
// kurulum (404, 401, 403, JSON olmayan yanıt) denetlenmez.
func vespaSearchVerdict(code int, body []byte) string {
	var s vespaSearch
	if json.Unmarshal(body, &s) != nil || s.Root == nil {
		return ""
	}
	for _, e := range s.Root.Errors {
		if e.Code != 0 && e.Code != 10 && e.Code != 12 {
			continue
		}
		msg := "Vespa içerik kümesine ulaşılamıyor"
		if src := strings.TrimSpace(e.Source); src != "" {
			msg += " (" + truncate(src, 60) + ")"
		}
		detail := strings.TrimSpace(e.Summary)
		if m := strings.TrimSpace(e.Message); m != "" {
			if detail != "" {
				detail += ": "
			}
			detail += m
		}
		if detail != "" {
			msg += ": " + truncate(detail, 200)
		}
		return msg
	}
	return ""
}

// vespaTenantList config sunucusunun kiracı listesi yanıtını tanır
// ({"tenants":["default"]}; eski sürümler düz dizi verir).
func vespaTenantList(b []byte) bool {
	var o struct {
		Tenants []string `json:"tenants"`
	}
	if json.Unmarshal(b, &o) == nil && len(o.Tenants) > 0 {
		return true
	}
	var l []string
	return json.Unmarshal(b, &l) == nil && len(l) > 0
}
