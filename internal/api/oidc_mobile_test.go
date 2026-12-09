package api

import (
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// mobileSSO tarayıcı oturumu gibi start -> sağlayıcı -> callback akışını
// yürütür, bekci://oidc dönüşündeki sorguyu verir.
func mobileSSO(t *testing.T, base, query string) url.Values {
	t.Helper()
	jar, _ := cookiejar.New(nil)
	c := &http.Client{Jar: jar, Timeout: 10 * time.Second, CheckRedirect: func(r *http.Request, _ []*http.Request) error {
		if r.URL.Scheme == "bekci" {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	resp, err := c.Get(base + "/api/mobile/oidc/start?" + query)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	loc := resp.Header.Get("Location")
	if resp.StatusCode != http.StatusFound || !strings.HasPrefix(loc, "bekci://oidc?") {
		t.Fatalf("bekci:// dönüşü bekleniyordu: %d %q", resp.StatusCode, loc)
	}
	u, _ := url.Parse(loc)
	return u.Query()
}

func pkcePair(seed string) (verifier, challenge string) {
	verifier = strings.Repeat(seed, 50)[:50]
	sum := sha256.Sum256([]byte(verifier))
	return verifier, base64.RawURLEncoding.EncodeToString(sum[:])
}

// 503: mobil OIDC girişi uçtan uca.
func TestMobileOIDC(t *testing.T) {
	idp := newFakeIdP(t)
	var skew atomic.Int64
	admin := newEnv(t, func(s *Server) {
		s.BaseURL = ""
		s.now = func() time.Time { return time.Now().Add(time.Duration(skew.Load())) }
	})
	admin.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	xu := map[string]string{"X-Uptime": "1"}

	// OIDC kapalıyken info oidc_mobile false, start hata koduyla döner.
	var info map[string]any
	_, _, data := admin.rawReq("GET", "/api/mobile/info", nil, nil)
	json.Unmarshal(data, &info)
	if info["features"].(map[string]any)["oidc_mobile"] != false || info["oidc_start"] != "" {
		t.Fatalf("kapalı OIDC info: %s", data)
	}
	v, ch := pkcePair("a")
	if q := mobileSSO(t, admin.srv.URL, "challenge="+ch); q.Get("error") != "disabled" {
		t.Fatalf("kapalı: %v", q)
	}

	cfg := map[string]any{"enabled": true, "name": "Şirket SSO", "issuer": idp.srv.URL, "client_id": "client-1", "client_secret": "secret-1",
		"link_email": true, "local_login": true}
	admin.mustDo("PUT", "/api/settings/oidc", cfg, nil, 200)
	admin.mustDo("POST", "/api/users", map[string]any{"username": "ayse", "role": "editor", "password": "gecici-sifre-1", "email": "ayse@ornek.com"}, nil, 201)

	_, _, data = admin.rawReq("GET", "/api/mobile/info", nil, nil)
	json.Unmarshal(data, &info)
	if info["features"].(map[string]any)["oidc_mobile"] != true || info["oidc_start"] != "/api/mobile/oidc/start" || info["oidc_name"] != "Şirket SSO" {
		t.Fatalf("açık OIDC info: %s", data)
	}

	// bekci:// dışı dönüş adresi: yönlendirme yok, 400.
	for _, bad := range []string{"https://kotu.example/x", "bekci://baska", "bekci://oidc/../x", "//kotu.example"} {
		resp, err := http.Get(admin.srv.URL + "/api/mobile/oidc/start?challenge=" + ch + "&redirect=" + url.QueryEscape(bad))
		if err != nil {
			t.Fatal(err)
		}
		resp.Body.Close()
		if resp.StatusCode != 400 || resp.Header.Get("Location") != "" {
			t.Fatalf("redirect %q reddedilmeli: %d", bad, resp.StatusCode)
		}
	}
	// challenge eksik/bozuk.
	if q := mobileSSO(t, admin.srv.URL, "redirect=bekci://oidc&challenge=kisa"); q.Get("error") != "challenge" {
		t.Fatalf("bozuk challenge: %v", q)
	}

	// Başarılı akış: kod -> exchange -> ubm_ ile /api/mobile/home.
	q := mobileSSO(t, admin.srv.URL, "redirect="+url.QueryEscape("bekci://oidc")+"&challenge="+ch)
	code := q.Get("code")
	if code == "" || q.Get("error") != "" {
		t.Fatalf("kod yok: %v", q)
	}
	body := map[string]any{"code": code, "verifier": v, "device_name": "Ayşe iPhone", "access": "respond"}
	// CSRF: X-Uptime başlığı gerekir (muafiyet yok).
	if st, _, _ := admin.rawReq("POST", "/api/mobile/oidc/exchange", nil, body); st != 403 {
		t.Fatalf("X-Uptime olmadan 403 bekleniyordu: %d", st)
	}
	st, _, data := admin.rawReq("POST", "/api/mobile/oidc/exchange", xu, body)
	var lr mobileLoginResp
	json.Unmarshal(data, &lr)
	if st != 200 || !strings.HasPrefix(lr.Token, "ubm_") || lr.Role != store.RoleEditor || !lr.Device.Current {
		t.Fatalf("exchange: %d %s", st, data)
	}
	if !strings.Contains(string(data), `"username":"ayse"`) {
		t.Fatalf("kullanıcı: %s", data)
	}
	if st, d := admin.mobile("GET", "/api/mobile/home", lr.Token, nil); st != 200 {
		t.Fatalf("home: %d %s", st, d)
	}
	// Tekrar kullanım 400.
	if st, _, d := admin.rawReq("POST", "/api/mobile/oidc/exchange", xu, body); st != 400 || !strings.Contains(string(d), "oidc_code") {
		t.Fatalf("tekrar kullanım: %d %s", st, d)
	}

	// Yanlış verifier 400; kod yanar (doğrusu da artık geçmez).
	q = mobileSSO(t, admin.srv.URL, "challenge="+ch)
	v2, _ := pkcePair("b")
	body = map[string]any{"code": q.Get("code"), "verifier": v2}
	if st, _, d := admin.rawReq("POST", "/api/mobile/oidc/exchange", xu, body); st != 400 || !strings.Contains(string(d), "oidc_verifier") {
		t.Fatalf("yanlış verifier: %d %s", st, d)
	}
	body["verifier"] = v
	if st, _, _ := admin.rawReq("POST", "/api/mobile/oidc/exchange", xu, body); st != 400 {
		t.Fatalf("yanan kod: %d", st)
	}

	// Süre dolmuş (60 sn) 400.
	q = mobileSSO(t, admin.srv.URL, "challenge="+ch)
	skew.Store(int64(61 * time.Second))
	body = map[string]any{"code": q.Get("code"), "verifier": v}
	if st, _, d := admin.rawReq("POST", "/api/mobile/oidc/exchange", xu, body); st != 400 || !strings.Contains(string(d), "oidc_code") {
		t.Fatalf("süre dolmuş: %d %s", st, d)
	}
	skew.Store(0)

	// Devre dışı hesap: sağlayıcı dönüşü hata koduyla bekci://.
	var users []store.User
	admin.mustDo("GET", "/api/users", nil, &users, 200)
	for _, u := range users {
		if u.Username == "ayse" {
			admin.mustDo("PUT", "/api/users/"+itoa(u.ID), map[string]any{"username": "ayse", "role": "editor", "email": "ayse@ornek.com", "disabled": true}, nil, 200)
		}
	}
	if q := mobileSSO(t, admin.srv.URL, "challenge="+ch); q.Get("error") != "disabled_account" {
		t.Fatalf("devre dışı hesap: %v", q)
	}
}
