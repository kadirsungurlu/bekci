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

// authentik izleyicisi. Kimliksiz GET /-/health/live/ ve /-/health/ready/
// 200/204 değilse down (ready: veritabanı + önbellek). API belirteci
// verilirse (Directory > Tokens, intent API) GET /api/v3/outposts/instances/
// sayfalı okunur, her outpost için /api/v3/outposts/instances/{pk}/health/
// kaydı yoksa ya da en yeni last_seen max_outpost_age_min dakikadan eskiyse
// sağlıksız; sağlıksız outpost sayısı max_down sınırını aşarsa down, ilk 5
// ad iletide. outposts (virgülle, sonda * önek) outpost adına uyar; uyan
// yoksa down. /api/v3/admin/workers/ işçi sayısı 0 ise down (uç yoksa
// atlanır), /api/v3/admin/version/ sürüm ve güncelleme iletide. Yalnız
// okuma; yönlendirme izlenmez, belirteç iletiye girmez.

type AuthentikConfig struct {
	URL       string `json:"url"`
	Token     string `json:"token,omitempty"`
	Outposts  string `json:"outposts,omitempty"`
	MaxAgeMin int    `json:"max_outpost_age_min,omitempty"`
	MaxDown   int    `json:"max_down"`
	IgnoreTLS bool   `json:"ignore_tls"`
}

type authentikChecker struct{}

func init() { Register("authentik", authentikChecker{}) }

func (authentikChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c AuthentikConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	for _, s := range []string{"/-/health/live", "/-/health/ready", "/if/admin", "/api/v3"} {
		c.URL = strings.TrimRight(strings.TrimSuffix(c.URL, s), "/")
	}
	if c.URL == "" {
		return nil, invalid("authentik adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" || u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("authentik adresi http:// ya da https:// ile başlamalı, sorgu ya da kimlik içermemeli")
	}
	c.Token = strings.TrimSpace(c.Token)
	if len(c.Token) > 4096 || strings.ContainsAny(c.Token, "\r\n \t\"") {
		return nil, invalid("authentik API belirteci geçersiz")
	}
	parts := argocdList(c.Outposts)
	if len(parts) > 100 || len(strings.Join(parts, ",")) > 2000 {
		return nil, invalid("authentik outpost süzgeci çok uzun")
	}
	c.Outposts = strings.Join(parts, ",")
	if c.Outposts != "" && c.Token == "" {
		return nil, invalid("authentik outpost süzgeci için API belirteci gerekli")
	}
	if c.MaxAgeMin == 0 {
		c.MaxAgeMin = 5
	}
	if c.MaxAgeMin < 1 || c.MaxAgeMin > 1440 {
		return nil, invalid("Outpost son görülme sınırı 1-1440 dakika olmalı")
	}
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("En çok sağlıksız outpost 0-1000 olmalı")
	}
	return encode(c), nil
}

func (authentikChecker) Target(raw json.RawMessage) string {
	var c AuthentikConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

// authentikHealth /-/health/* yanıt kodunu değerlendirir (saf).
func authentikHealth(which string, code int) (bool, string) {
	switch {
	case code == http.StatusOK || code == http.StatusNoContent:
		return true, ""
	case code >= 300 && code < 400:
		return false, fmt.Sprintf("authentik yönlendirdi (HTTP %d): adresi denetleyin", code)
	case code == http.StatusNotFound:
		return false, "authentik sağlık ucu bulunamadı (HTTP 404): adresi denetleyin"
	case which == "ready":
		return false, fmt.Sprintf("authentik hazır değil (HTTP %d): veritabanı ya da önbellek erişilemiyor", code)
	}
	return false, fmt.Sprintf("authentik yanıtı HTTP %d", code)
}

// authentikAuthErr kimlikli uç hata kodunu iletiye çevirir.
func authentikAuthErr(code int, body []byte) string {
	switch {
	case code == http.StatusForbidden && strings.Contains(string(body), "Token invalid/expired"):
		// authentik 2026 geçersiz belirtece 401 değil 403 döndürür.
		return "authentik API belirteci geçersiz ya da süresi dolmuş (HTTP 403)"
	case code == http.StatusUnauthorized:
		return "authentik API belirteci reddedildi (HTTP 401)"
	case code == http.StatusForbidden:
		return "authentik API belirtecinin yetkisi yok (HTTP 403)"
	case code >= 300 && code < 400:
		return fmt.Sprintf("authentik yönlendirdi (HTTP %d): adresi denetleyin", code)
	}
	return fmt.Sprintf("authentik API'si HTTP %d", code)
}

type authentikOutpost struct {
	PK   string `json:"pk"`
	Name string `json:"name"`
}

type authentikPage struct {
	Pagination struct {
		Next int `json:"next"`
	} `json:"pagination"`
	Results []authentikOutpost `json:"results"`
}

// authentikLastSeen outpost sağlık kayıtlarından en yeni zamanı verir (saf).
func authentikLastSeen(body []byte) (time.Time, bool) {
	var hs []struct {
		LastSeen string `json:"last_seen"`
	}
	if json.Unmarshal(body, &hs) != nil {
		return time.Time{}, false
	}
	var last time.Time
	for _, h := range hs {
		if t, err := time.Parse(time.RFC3339Nano, h.LastSeen); err == nil && t.After(last) {
			last = t
		}
	}
	return last, !last.IsZero()
}

// authentikWorkers işçi ucunun (/api/v3/tasks/workers/, eskide /api/v3/admin/workers/) yanıtından işçi sayısını okur:
// yeni sürümler dizi, eskiler {"count": n} döner (saf).
func authentikWorkers(body []byte) (int, bool) {
	var list []json.RawMessage
	if json.Unmarshal(body, &list) == nil {
		return len(list), true
	}
	var o struct {
		Count *int `json:"count"`
	}
	if json.Unmarshal(body, &o) == nil && o.Count != nil {
		return *o.Count, true
	}
	return 0, false
}

func (authentikChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c AuthentikConfig
	json.Unmarshal(raw, &c)
	if c.MaxAgeMin == 0 {
		c.MaxAgeMin = 5
	}
	client := &http.Client{
		Transport: &http.Transport{
			Proxy:             http.ProxyFromEnvironment,
			DialContext:       netguard.DialContext,
			DisableKeepAlives: true,
			TLSClientConfig:   &tls.Config{InsecureSkipVerify: c.IgnoreTLS},
		},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
	get := func(path string, auth bool) (int, []byte, error) {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.URL+path, nil)
		if err != nil {
			return 0, nil, err
		}
		req.Header.Set("Accept", "application/json")
		if auth && c.Token != "" {
			req.Header.Set("Authorization", "Bearer "+c.Token)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, nil, err
		}
		defer resp.Body.Close()
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		return resp.StatusCode, body, nil
	}
	start := time.Now()
	code, _, err := get("/-/health/live/", false)
	ping := time.Since(start).Milliseconds()
	fail := func(msg string) Result { return Result{Up: false, PingMs: ping, Message: msg} }
	if err != nil {
		return fail(describeErr(ctx, err))
	}
	if ok, msg := authentikHealth("live", code); !ok {
		return fail(msg)
	}
	if code, _, err = get("/-/health/ready/", false); err != nil {
		return fail(describeErr(ctx, err))
	}
	if ok, msg := authentikHealth("ready", code); !ok {
		return fail(msg)
	}
	if c.Token == "" {
		return Result{Up: true, PingMs: ping, Message: "authentik çalışıyor"}
	}
	var names []string
	if c.Outposts != "" {
		names = strings.Split(c.Outposts, ",")
	}
	var outposts []authentikOutpost
	for page := 1; page > 0 && page <= 20; {
		code, body, err := get(fmt.Sprintf("/api/v3/outposts/instances/?page=%d&page_size=100", page), true)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		if code != http.StatusOK {
			return fail(authentikAuthErr(code, body))
		}
		var p authentikPage
		if json.Unmarshal(body, &p) != nil {
			return fail("authentik outpost yanıtı okunamadı")
		}
		if !jsonHas(body, "results") {
			return fail("authentik beklenmeyen yanıt: outpost listesi (results) yok")
		}
		for _, o := range p.Results {
			if names == nil || netbirdMatch(names, o.Name) {
				outposts = append(outposts, o)
			}
		}
		if p.Pagination.Next <= page {
			break
		}
		page = p.Pagination.Next
	}
	if names != nil && len(outposts) == 0 {
		return fail("authentik: süzgece uyan outpost yok")
	}
	if len(outposts) > 50 {
		outposts = outposts[:50]
	}
	limit := time.Duration(c.MaxAgeMin) * time.Minute
	var bad []string
	for _, o := range outposts {
		code, body, err := get("/api/v3/outposts/instances/"+url.PathEscape(o.PK)+"/health/", true)
		if err != nil {
			return fail(describeErr(ctx, err))
		}
		if code != http.StatusOK {
			return fail(authentikAuthErr(code, body))
		}
		if last, ok := authentikLastSeen(body); !ok || time.Since(last) > limit {
			bad = append(bad, truncate(o.Name, 60))
		}
	}
	if len(bad) > c.MaxDown {
		sort.Strings(bad)
		n := len(bad)
		if len(bad) > 5 {
			bad = bad[:5]
		}
		return fail(fmt.Sprintf("authentik: %d outpost bağlı değil: %s", n, strings.Join(bad, ", ")))
	}
	msg := fmt.Sprintf("authentik çalışıyor: %d outpost, %d bağlı değil", len(outposts), len(bad))
	code, body, err := get("/api/v3/tasks/workers/", true)
	if err == nil && code == http.StatusNotFound { // 2025.10 öncesi
		code, body, err = get("/api/v3/admin/workers/", true)
	}
	if err == nil && code == http.StatusOK {
		if n, ok := authentikWorkers(body); ok {
			if n == 0 {
				return fail("authentik: çalışan işçi yok")
			}
			msg += "; " + fmt.Sprintf("authentik işçi sayısı %d", n)
		}
	}
	if code, body, err := get("/api/v3/admin/version/", true); err == nil && code == http.StatusOK {
		var v struct {
			Current  string `json:"version_current"`
			Outdated bool   `json:"outdated"`
		}
		if json.Unmarshal(body, &v) == nil && v.Current != "" {
			msg += "; " + fmt.Sprintf("authentik sürümü %s", truncate(v.Current, 40))
			if v.Outdated {
				msg += "; " + "authentik güncellemesi var"
			}
		}
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}
