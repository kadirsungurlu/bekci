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

// Kendi barındırılan Supabase (Kong ağ geçidi, varsayılan 8000). Her bileşen
// anon anahtarla (apikey + Authorization: Bearer) ayrı okunur:
//   auth    GET /auth/v1/health     (GoTrue; 200 + JSON, sürüm iletiye)
//   rest    GET /rest/v1/           (PostgREST; 200, 503 = veritabanına ulaşamıyor)
//   storage GET /storage/v1/status  (Storage API; 200)
// 401/403 anahtar reddi, 404 bileşen yönlendirilmemiş sayılır. Düşen
// bileşenler (en çok üç) iletide adıyla yazılır. Yönlendirme izlenmez.

var supabaseComponents = []string{"auth", "rest", "storage"}

var supabasePaths = map[string]string{
	"auth":    "/auth/v1/health",
	"rest":    "/rest/v1/",
	"storage": "/storage/v1/status",
}

type SupabaseConfig struct {
	URL        string `json:"url"`                  // ör. http://10.0.0.5:8000
	AnonKey    string `json:"anon_key"`             // ANON_KEY (ya da service_role)
	Components string `json:"components,omitempty"` // auth,rest,storage alt kümesi; boş = hepsi
	IgnoreTLS  bool   `json:"ignore_tls"`
}

type supabaseChecker struct{}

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
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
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
	denied := 0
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
			failed = append(failed, comp+" ("+truncate(describeErr(ctx, err), 60)+")")
			continue
		}
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		resp.Body.Close()
		code := resp.StatusCode
		switch {
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			denied++
			failed = append(failed, fmt.Sprintf("%s (HTTP %d)", comp, code))
		case code != http.StatusOK:
			failed = append(failed, fmt.Sprintf("%s (HTTP %d)", comp, code))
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
		if denied == len(list) {
			return Result{Up: false, PingMs: ping, Message: "Supabase anahtarı reddedildi (HTTP 401/403): anon anahtarı denetleyin"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Supabase bileşeni çalışmıyor: %s", strings.Join(failed, ", "))}
	}
	if version != "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Supabase sağlıklı: %s (auth sürüm %s)", strings.Join(list, ", "), version)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Supabase sağlıklı: %s", strings.Join(list, ", "))}
}
