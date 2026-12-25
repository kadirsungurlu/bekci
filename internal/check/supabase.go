package check

import (
	"bytes"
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

// Kendi barındırılan Supabase (ağ geçidi Envoy ya da Kong, varsayılan 8000).
// Her bileşen anahtarla (apikey + Authorization: Bearer) ayrı okunur:
//   auth    GET /auth/v1/health     (GoTrue; 200 + JSON, sürüm iletiye)
//   rest    GET /rest/v1/<olmayan>  (PostgREST; 404 + kendi hata kodu = ayakta.
//           Kök /rest/v1/ güncel geçitlerde yalnız service_role'e açık, anon 403 alır)
//   storage GET /storage/v1/bucket  (Storage; 200 + dizi. /status geçitte anahtarsız
//           açıktır ve veritabanı dururken de 200 döner; bu uç veritabanına gider)
// 401/403 (Storage'da 400 + statusCode 401/403) anahtar reddi sayılır. Düşen
// bileşenler iletide adıyla yazılır. Yönlendirme izlenmez.

var supabaseComponents = []string{"auth", "rest", "storage"}

var supabasePaths = map[string]string{
	"auth":    "/auth/v1/health",
	"rest":    "/rest/v1/bekci_denetim_yok",
	"storage": "/storage/v1/bucket",
}

type SupabaseConfig struct {
	URL        string `json:"url"`                  // ör. http://10.0.0.5:8000
	AnonKey    string `json:"anon_key"`             // ANON_KEY ya da SUPABASE_PUBLISHABLE_KEY
	Components string `json:"components,omitempty"` // auth,rest,storage alt kümesi; boş = hepsi
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type supabaseChecker struct{}

// supabaseVerdict bir bileşenin yanıtını yorumlar: boş neden = çalışıyor.
func supabaseVerdict(comp string, code int, body []byte) (reason string, denied bool) {
	reason = fmt.Sprintf("HTTP %d", code)
	if code == http.StatusUnauthorized || code == http.StatusForbidden {
		return reason, true
	}
	b := bytes.TrimSpace(body)
	switch comp {
	case "rest":
		// Tablo yok: PGRST205 (eski sürümlerde PGRST200 ya da Postgres 42P01).
		var e struct {
			Code string `json:"code"`
		}
		json.Unmarshal(b, &e)
		if code == http.StatusNotFound && (strings.HasPrefix(e.Code, "PGRST") || e.Code == "42P01") {
			return "", false
		}
	case "storage":
		var e struct {
			Status string `json:"statusCode"`
		}
		json.Unmarshal(b, &e)
		if code == http.StatusBadRequest && (e.Status == "401" || e.Status == "403") {
			return reason, true
		}
	}
	if code != http.StatusOK {
		return reason, false
	}
	if comp != "auth" && !bytes.HasPrefix(b, []byte("[")) {
		return "beklenmeyen yanıt", false
	}
	return "", false
}

func init() { Register("supabase", supabaseChecker{}) }

func supabaseList(s string) []string {
	if strings.TrimSpace(s) == "" {
		return supabaseComponents
	}
	want := map[string]bool{}
	for _, p := range strings.Split(s, ",") {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" {
			want[p] = true
		}
	}
	out := []string{}
	for _, c := range supabaseComponents {
		if want[c] {
			out = append(out, c)
		}
	}
	return out
}

func (supabaseChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c SupabaseConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	// Studio aynı adresten açılır (/project/default); belgelerdeki uç adresleri de köke iner.
	c.URL = panoKoku(c.URL, "project", "organizations", "sign-in", "auth", "rest", "storage", "graphql", "functions", "realtime")
	if c.URL == "" {
		return nil, invalid("Supabase adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Supabase adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.AnonKey = strings.TrimSpace(c.AnonKey)
	if c.AnonKey == "" {
		return nil, invalid("Supabase anon anahtarı gerekli")
	}
	if strings.ContainsAny(c.AnonKey, " \t\r\n") {
		return nil, invalid("Supabase anahtarı boşluk içermemeli")
	}
	for _, p := range strings.Split(c.Components, ",") {
		p = strings.ToLower(strings.TrimSpace(p))
		if p != "" && supabasePaths[p] == "" {
			return nil, invalid("Supabase bileşeni auth, rest ya da storage olmalı")
		}
	}
	list := supabaseList(c.Components)
	if len(list) == len(supabaseComponents) {
		c.Components = ""
	} else {
		c.Components = strings.Join(list, ",")
	}
	return encode(c), nil
}

func (supabaseChecker) Target(raw json.RawMessage) string {
	var c SupabaseConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func (supabaseChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c SupabaseConfig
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
	var failed []string
	var version string
	var connErr string
	denied, unreachable := 0, 0
	list := supabaseList(c.Components)
	for _, comp := range list {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+supabasePaths[comp], nil)
		if err != nil {
			return down(err.Error())
		}
		req.Header.Set("apikey", c.AnonKey)
		req.Header.Set("Authorization", "Bearer "+c.AnonKey)
		req.Header.Set("Accept", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			if ctx.Err() != nil {
				r := down(describeErr(ctx, err))
				r.PingMs = time.Since(start).Milliseconds()
				return r
			}
			connErr = describeErr(ctx, err)
			if strings.Contains(err.Error(), "server gave HTTP response to HTTPS client") {
				connErr = "Supabase bu portta TLS kullanmıyor: adresi http:// ile yazın"
			}
			unreachable++
			failed = append(failed, comp+" ("+truncate(connErr, 60)+")")
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		code := resp.StatusCode
		if strings.HasPrefix(c.URL, "http://") &&
			(code >= 300 && code < 400 && strings.HasPrefix(resp.Header.Get("Location"), "https://") ||
				code == http.StatusBadRequest && bytes.Contains(body, []byte("HTTP request was sent to HTTPS port"))) {
			return Result{Up: false, PingMs: time.Since(start).Milliseconds(), Message: "Supabase TLS bekliyor: adresi https:// ile yazın"}
		}
		reason, refused := supabaseVerdict(comp, code, body)
		if refused {
			denied++
		}
		switch {
		case reason != "":
			failed = append(failed, comp+" ("+reason+")")
		case comp == "auth":
			var h struct {
				Version string `json:"version"`
				Name    string `json:"name"`
			}
			if json.Unmarshal(body, &h) != nil {
				failed = append(failed, "auth (JSON değil)")
			} else if strings.TrimSpace(h.Version) == "" && strings.TrimSpace(h.Name) == "" {
				// GoTrue sağlık yanıtı version ve name taşır; {} ya da
				// {"error":..} Supabase değildir.
				failed = append(failed, "auth (beklenmeyen yanıt)")
			} else {
				version = truncate(strings.TrimSpace(h.Version), 40)
			}
		}
	}
	ping := time.Since(start).Milliseconds()
	if len(failed) > 0 {
		if unreachable == len(list) {
			return Result{Up: false, PingMs: ping, Message: connErr}
		}
		if denied == len(list) {
			return Result{Up: false, PingMs: ping, Message: "Supabase anahtarı reddedildi (HTTP 401/403): ANON_KEY ya da yayınlanabilir anahtarı denetleyin"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Supabase bileşeni çalışmıyor: %s", strings.Join(failed, ", "))}
	}
	if version != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Supabase sağlıklı: %s (auth sürüm %s)", strings.Join(list, ", "), version)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Supabase sağlıklı: %s", strings.Join(list, ", "))}
}
