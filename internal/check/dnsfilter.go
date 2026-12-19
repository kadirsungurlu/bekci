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

// DNS engelleyici izleyicisi (AdGuard Home / Pi-hole): engelleme kapalıysa down.
// AdGuard Home: GET /control/status (Basic kimlik) running ve protection_enabled;
// liste denetiminde /control/filtering/status (enabled, etkin listelerin kural
// toplamı ve en eski last_updated).
// Pi-hole v6: POST /api/auth (parola ya da uygulama parolası) -> sid,
// GET /api/dns/blocking "enabled" değilse down; liste denetiminde
// /api/stats/summary gravity.domains_being_blocked ve last_update; sonunda
// DELETE /api/auth (oturum sınırı dolmasın).

type DNSFilterConfig struct {
	URL         string `json:"url"`
	Product     string `json:"product"` // adguard | pihole
	Username    string `json:"username,omitempty"`
	Password    string `json:"password,omitempty"`
	CheckLists  bool   `json:"check_lists,omitempty"`
	MaxListAgeH int    `json:"max_list_age_h"`
	IgnoreTLS   bool   `json:"ignore_tls"`
}

type dnsFilterChecker struct{}

func init() { Register("dnsfilter", dnsFilterChecker{}) }

func (dnsFilterChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c DNSFilterConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	if c.Product == "" {
		c.Product = "adguard"
	}
	if c.Product != "adguard" && c.Product != "pihole" {
		return nil, invalid("Ürün adguard ya da pihole olmalı")
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	if c.URL == "" {
		return nil, invalid("Yönetim adresi gerekli")
	}
	u, err := url.Parse(c.URL)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, invalid("Yönetim adresi http:// ya da https:// ile başlamalı")
	}
	if u.RawQuery != "" || u.Fragment != "" || u.User != nil {
		return nil, invalid("Yönetim adresinde sorgu ya da kimlik olmamalı")
	}
	path := strings.TrimRight(u.Path, "/")
	// Pi-hole'da sık yapıştırılan /admin ve /api eklerini at.
	if c.Product == "pihole" {
		path = strings.TrimSuffix(strings.TrimSuffix(path, "/api"), "/admin")
	}
	c.URL = u.Scheme + "://" + u.Host + path
	c.Username = strings.TrimSpace(c.Username)
	if c.Product == "pihole" {
		c.Username = ""
	} else if c.Username == "" && c.Password != "" {
		return nil, invalid("AdGuard Home kullanıcı adı gerekli")
	}
	if strings.ContainsAny(c.Username+c.Password, "\r\n") || len(c.Username) > 256 || len(c.Password) > 512 {
		return nil, invalid("Kullanıcı adı ya da parola geçersiz")
	}
	if c.MaxListAgeH < 0 || c.MaxListAgeH > 8760 {
		return nil, invalid("Liste yaşı sınırı 0-8760 saat olmalı")
	}
	if !c.CheckLists {
		c.MaxListAgeH = 0
	}
	return encode(c), nil
}

func (dnsFilterChecker) Target(raw json.RawMessage) string {
	var c DNSFilterConfig
	json.Unmarshal(raw, &c)
	if u, err := url.Parse(c.URL); err == nil && u.Host != "" {
		return u.Host
	}
	return c.URL
}

func dfName(p string) string {
	if p == "pihole" {
		return "Pi-hole"
	}
	return "AdGuard Home"
}

// dnsFilterState iki ürünün ortak görünümü (saf karar için).
type dnsFilterState struct {
	Running    bool
	Blocking   string // enabled | disabled | failed | unknown
	Version    string
	ListsOn    bool      // AdGuard filtering.enabled (Pi-hole için hep true)
	Rules      int       // etkin listelerin kural / alan adı toplamı
	Lists      int       // etkin liste sayısı (AdGuard); Pi-hole'da -1
	Oldest     time.Time // en eski liste güncellemesi; sıfır = hiç güncellenmedi
	OldestName string
}

func (dnsFilterChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c DNSFilterConfig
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
	name := dfName(c.Product)
	sid := ""
	do := func(method, path string, body []byte, v any) (int, error) {
		var rd io.Reader
		if body != nil {
			rd = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, c.URL+path, rd)
		if err != nil {
			return 0, err
		}
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		if c.Product == "adguard" && c.Username != "" {
			req.SetBasicAuth(c.Username, c.Password)
		}
		if sid != "" {
			req.Header.Set("X-FTL-SID", sid)
		}
		resp, err := client.Do(req)
		if err != nil {
			return 0, err
		}
		defer resp.Body.Close()
		b, err := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
		if err != nil {
			return resp.StatusCode, err
		}
		if v != nil && (resp.StatusCode == http.StatusOK || (path == "/api/auth" && resp.StatusCode == http.StatusUnauthorized)) && json.Unmarshal(b, v) != nil {
			return -1, nil
		}
		return resp.StatusCode, nil
	}
	bad := func(code int, ping int64) Result {
		switch {
		case code == -1:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt %s API'si gibi görünmüyor", name)}
		case code == http.StatusUnauthorized || code == http.StatusForbidden:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s kimlik bilgisini reddetti (HTTP %d)", name, code)}
		case code >= 300 && code < 400:
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s yönlendirdi (HTTP %d): adres https ile mi başlamalı?", name, code)}
		case code == http.StatusNotFound && c.Product == "pihole":
			return Result{Up: false, PingMs: ping, Message: "Pi-hole API'si bulunamadı (HTTP 404): Pi-hole v6 ya da üstü gerekli"}
		}
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Yanıt %s API'si gibi görünmüyor (HTTP %d)", name, code)}
	}
	start := time.Now()
	var st dnsFilterState
	var ping int64
	if c.Product == "adguard" {
		var s struct {
			Version  string `json:"version"`
			Running  *bool  `json:"running"`
			Protect  bool   `json:"protection_enabled"`
			Duration int64  `json:"protection_disabled_duration"`
		}
		code, err := do(http.MethodGet, "/control/status", nil, &s)
		ping = time.Since(start).Milliseconds()
		if err != nil {
			return down(describeErr(ctx, err))
		}
		if code != http.StatusOK || s.Running == nil {
			if code == http.StatusOK {
				code = -1
			}
			return bad(code, ping)
		}
		st.Running, st.Version, st.ListsOn, st.Lists = *s.Running, s.Version, true, -1
		st.Blocking = "enabled"
		if !s.Protect {
			st.Blocking = "disabled"
		}
		if c.CheckLists {
			var f struct {
				Enabled bool `json:"enabled"`
				Filters []struct {
					Name        string `json:"name"`
					URL         string `json:"url"`
					Enabled     bool   `json:"enabled"`
					RulesCount  int    `json:"rules_count"`
					LastUpdated string `json:"last_updated"`
				} `json:"filters"`
			}
			if code, err = do(http.MethodGet, "/control/filtering/status", nil, &f); err != nil {
				return down(describeErr(ctx, err))
			} else if code != http.StatusOK {
				return bad(code, ping)
			}
			st.ListsOn, st.Lists = f.Enabled, 0
			first := true
			for _, l := range f.Filters {
				if !l.Enabled {
					continue
				}
				st.Lists++
				st.Rules += l.RulesCount
				t, _ := time.Parse(time.RFC3339, l.LastUpdated)
				ln := l.Name
				if ln == "" {
					ln = l.URL
				}
				if first || t.Before(st.Oldest) {
					st.Oldest, st.OldestName, first = t, ln, false
				}
			}
		}
	} else {
		var a struct {
			Session struct {
				Valid   bool    `json:"valid"`
				TOTP    bool    `json:"totp"`
				SID     *string `json:"sid"`
				Message string  `json:"message"`
			} `json:"session"`
		}
		body, _ := json.Marshal(map[string]string{"password": c.Password})
		code, err := do(http.MethodPost, "/api/auth", body, &a)
		ping = time.Since(start).Milliseconds()
		if err != nil {
			return down(describeErr(ctx, err))
		}
		if code == http.StatusUnauthorized && a.Session.TOTP {
			return Result{Up: false, PingMs: ping, Message: "Pi-hole iki adımlı doğrulama istiyor: Ayarlar > Web arayüzü / API bölümünden uygulama parolası oluşturup onu girin"}
		}
		if code == http.StatusTooManyRequests {
			return Result{Up: false, PingMs: ping, Message: "Pi-hole oturum sınırı dolu (HTTP 429): webserver.api.max_sessions"}
		}
		if code != http.StatusOK || !a.Session.Valid {
			if code == http.StatusOK {
				code = -1
			}
			return bad(code, ping)
		}
		if a.Session.SID != nil {
			sid = *a.Session.SID
			defer func() {
				// Oturumu kapat; denetim bağlamı bitmiş olabilir, kısa ayrı süre.
				lctx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 3*time.Second)
				defer cancel()
				if req, err := http.NewRequestWithContext(lctx, http.MethodDelete, c.URL+"/api/auth", nil); err == nil {
					req.Header.Set("X-FTL-SID", sid)
					if resp, err := client.Do(req); err == nil {
						resp.Body.Close()
					}
				}
			}()
		}
		var b struct {
			Blocking string `json:"blocking"`
		}
		if code, err = do(http.MethodGet, "/api/dns/blocking", nil, &b); err != nil {
			return down(describeErr(ctx, err))
		} else if code != http.StatusOK || b.Blocking == "" {
			if code == http.StatusOK {
				code = -1
			}
			return bad(code, ping)
		}
		st.Running, st.Blocking, st.ListsOn, st.Lists = true, b.Blocking, true, -1
		if c.CheckLists {
			var s struct {
				Gravity struct {
					Domains    int   `json:"domains_being_blocked"`
					LastUpdate int64 `json:"last_update"`
				} `json:"gravity"`
			}
			if code, err = do(http.MethodGet, "/api/stats/summary", nil, &s); err != nil {
				return down(describeErr(ctx, err))
			} else if code != http.StatusOK {
				return bad(code, ping)
			}
			st.Rules, st.OldestName = s.Gravity.Domains, "gravity"
			if s.Gravity.LastUpdate > 0 {
				st.Oldest = time.Unix(s.Gravity.LastUpdate, 0)
			}
		}
	}
	return dnsFilterVerdict(c, st, time.Now(), ping)
}

// dnsFilterVerdict durumu yapılandırmaya göre değerlendirir (saf).
func dnsFilterVerdict(c DNSFilterConfig, st dnsFilterState, now time.Time, ping int64) Result {
	name := dfName(c.Product)
	ver := ""
	if st.Version != "" {
		ver = " " + st.Version
	}
	if !st.Running {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: DNS sunucusu çalışmıyor", name)}
	}
	switch st.Blocking {
	case "enabled":
	case "disabled":
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: engelleme kapalı", name)}
	default:
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: engelleme durumu %s", name, st.Blocking)}
	}
	if !c.CheckLists {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s%s: engelleme açık", name, ver)}
	}
	if !st.ListsOn {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: engelleme listeleri (süzme) kapalı", name)}
	}
	if st.Lists == 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: etkin engelleme listesi yok", name)}
	}
	if st.Rules <= 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: engelleme listeleri boş (0 kural): listeler indirilemiyor olabilir", name)}
	}
	if c.MaxListAgeH > 0 {
		if st.Oldest.IsZero() {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %s listesi hiç güncellenmedi", name, st.OldestName)}
		}
		if age := now.Sub(st.Oldest); age > time.Duration(c.MaxListAgeH)*time.Hour {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%s: %s listesi %d saattir güncellenmedi (sınır %d)", name, st.OldestName, int(age.Hours()), c.MaxListAgeH)}
		}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("%s%s: engelleme açık, %d kural", name, ver, st.Rules)}
}
