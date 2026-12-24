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

// Directus (varsayılan 8055). GET /server/health: gövde {"status":"ok|warn|error"},
// error durumunda HTTP 503. Kimliksiz yanıtta yalnız status gelir; isteğe bağlı
// yönetici belirteci (statik belirteç, Bearer) verilirse releaseId (sürüm) ve
// checks (veritabanı, önbellek, depolama, e-posta) da gelir, sorunlu denetimlerin
// adları iletiye yazılır. warn çalışıyor sayılır (iletide uyarı); warn_down açıksa
// çalışmıyor sayılır. Directus 12 kimliksiz /server/health isteğine 403 verir;
// belirteç yoksa kimliksiz açık olan ve ayarları veritabanından okuyan
// /server/info yoklanır (veritabanı durunca 500). warn_down durum bilgisi
// gerektirdiğinden o zaman belirteç istenir. Yönlendirme izlenmez.

type DirectusConfig struct {
	URL       string `json:"url"` // ör. http://10.0.0.5:8055
	Token     string `json:"token,omitempty"`
	WarnDown  bool   `json:"warn_down,omitempty"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type directusChecker struct{}

func init() { Register("directus", directusChecker{}) }

func (directusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DirectusConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = panoAdresi(panoKoku(c.URL, "admin"), "/server/health", "/server/info", "/server/ping")
	if c.URL == "" {
		return nil, invalid("Directus adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Directus adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n") {
		return nil, invalid("Directus belirteci geçersiz")
	}
	return encode(c), nil
}

func (directusChecker) Target(raw json.RawMessage) string {
	var c DirectusConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

type directusHealth struct {
	Status    string `json:"status"`
	ReleaseID string `json:"releaseId"`
	Checks    map[string][]struct {
		Status string `json:"status"`
	} `json:"checks"`
}

// sorunlu: verilen düzeydeki (warn ya da error) denetim adları, sıralı, en çok 3.
func (h directusHealth) sorunlu(level string) string {
	var ad []string
	for k, list := range h.Checks {
		for _, c := range list {
			if c.Status == level {
				ad = append(ad, k)
				break
			}
		}
	}
	sort.Strings(ad)
	ek := ""
	if len(ad) > 3 {
		ek = fmt.Sprintf(" +%d", len(ad)-3)
		ad = ad[:3]
	}
	return truncate(strings.Join(ad, ", "), 160) + ek
}

// directusForbidden gövdenin Directus'un FORBIDDEN hatası olup olmadığına bakar;
// önündeki vekilin 403'ü ayrı tutulur.
func directusForbidden(body []byte) bool {
	var e struct {
		Errors []struct {
			Extensions struct {
				Code string `json:"code"`
			} `json:"extensions"`
		} `json:"errors"`
	}
	return json.Unmarshal(body, &e) == nil && len(e.Errors) > 0 && e.Errors[0].Extensions.Code == "FORBIDDEN"
}

func directusServerErr(code int) string {
	return fmt.Sprintf("Directus sunucu hatası (HTTP %d): veritabanına ulaşamıyor olabilir", code)
}

func (directusChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DirectusConfig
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
		req.Header.Set("Accept", "application/health+json, application/json")
		if c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		return resp.StatusCode, body, nil
	}
	code, body, err := get("/server/health")
	if err != nil {
		r := down(describeErr(ctx, err))
		r.PingMs = time.Since(start).Milliseconds()
		return r
	}
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }

	var h directusHealth
	jsonOK := json.Unmarshal(body, &h) == nil && h.Status != ""
	switch {
	case code == http.StatusNotFound:
		return fail("Directus sağlık ucu bulunamadı (HTTP 404): adresi denetleyin")
	case code >= 300 && code < 400:
		return fail(fmt.Sprintf("Directus yönlendirdi (HTTP %d): adresi denetleyin", code))
	case (code == http.StatusUnauthorized || code == http.StatusForbidden) && c.Token != "":
		return fail(fmt.Sprintf("Directus belirteci reddedildi (HTTP %d)", code))
	case code == http.StatusForbidden && directusForbidden(body):
		if c.WarnDown {
			return fail("Directus sağlık ucu belirteç istiyor (HTTP 403): uyarıları izlemek için belirteç yazın")
		}
		code, body, err := get("/server/info")
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		ping = time.Since(start).Milliseconds()
		var info struct {
			Data struct {
				Project map[string]any `json:"project"`
			} `json:"data"`
		}
		switch {
		case code >= 500:
			return fail(directusServerErr(code))
		case code != http.StatusOK:
			return fail(fmt.Sprintf("Directus sağlık ucu belirteç istiyor (HTTP %d): belirteç yazın", http.StatusForbidden))
		case json.Unmarshal(body, &info) != nil || info.Data.Project == nil:
			return fail("Directus sağlık yanıtı okunamadı: adres Directus değil olabilir")
		}
		return Result{Up: true, PingMs: ping, Message: "Directus çalışıyor (ayrıntılı sağlık durumu için belirteç gerekli)"}
	case jsonOK && h.Status == "error":
		if s := h.sorunlu("error"); s != "" {
			return fail(fmt.Sprintf("Directus sağlıksız: %s", s))
		}
		return fail(fmt.Sprintf("Directus sağlıksız (HTTP %d)", code))
	case code == http.StatusInternalServerError:
		return fail(directusServerErr(code))
	case code != http.StatusOK:
		return fail(fmt.Sprintf("Directus yanıtı HTTP %d", code))
	case !jsonOK:
		return fail("Directus sağlık yanıtı okunamadı: adres Directus değil olabilir")
	}
	ver := truncate(strings.TrimSpace(h.ReleaseID), 40)
	switch h.Status {
	case "ok":
		if ver != "" {
			return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Directus sağlıklı (sürüm %s)", ver)}
		}
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s sağlıklı", "Directus")}
	case "warn":
		msg := "Directus çalışıyor, uyarı var"
		if s := h.sorunlu("warn"); s != "" {
			msg = fmt.Sprintf("Directus çalışıyor, uyarı: %s", s)
		}
		return Result{Up: !c.WarnDown, PingMs: ping, Message: msg}
	}
	return fail(fmt.Sprintf("Directus sağlık durumu beklenmedik: %s", truncate(h.Status, 40)))
}
