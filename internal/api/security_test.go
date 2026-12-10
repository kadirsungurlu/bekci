package api

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Bulgu (O-1): yönetici rollü API anahtarı kullanıcı açıp şifre sıfırlayarak
// "yalnızca oturum" korumalarını dolaylı aşabiliyordu. Kullanıcı yönetiminin
// yazma uçları anahtarla kapalı; listeleme serbest.
func TestAPIKeyCannotManageUsers(t *testing.T) {
	f := newFeatureEnv(t)
	_, victim := f.newUser("izleyici1", store.RoleViewer, nil)
	key := f.newKey("yönetici", store.RoleAdmin, 0)
	hdr := bearer(key.Secret)

	if code, _, _ := f.rawReq("GET", "/api/users", hdr, nil); code != 200 {
		t.Fatalf("anahtarla kullanıcı listesi: %d, 200 bekleniyordu", code)
	}
	cases := []struct {
		method, path string
		body         any
	}{
		{"POST", "/api/users", map[string]any{"username": "saldirgan", "role": "admin", "password": "cok-gizli-sifre-2"}},
		{"PUT", fmt.Sprintf("/api/users/%d", victim.ID), map[string]any{"role": "admin"}},
		{"POST", fmt.Sprintf("/api/users/%d/password", victim.ID), map[string]any{"password": "yeni-gizli-sifre"}},
		{"POST", fmt.Sprintf("/api/users/%d/2fa/reset", victim.ID), map[string]any{}},
		{"DELETE", fmt.Sprintf("/api/users/%d", victim.ID), nil},
	}
	for _, c := range cases {
		if code, _, body := f.rawReq(c.method, c.path, hdr, c.body); code != 401 {
			t.Errorf("anahtarla %s %s: %d, 401 bekleniyordu: %s", c.method, c.path, code, body)
		}
	}
	// Oturumla aynı işlemler çalışır.
	f.mustDo("PUT", fmt.Sprintf("/api/users/%d", victim.ID), map[string]any{"role": "editor"}, nil, 200)
	f.mustDo("POST", fmt.Sprintf("/api/users/%d/password", victim.ID), map[string]any{"password": "yeni-gizli-sifre"}, nil, 200)
}

func TestSessionOnlyTable(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{"GET", "/api/users", false},
		{"POST", "/api/users", true},
		{"PUT", "/api/users/3", true},
		{"DELETE", "/api/users/3", true},
		{"POST", "/api/users/3/password", true},
		{"POST", "/api/users/3/2fa/reset", true},
		{"GET", "/api/export", true},
		{"POST", "/api/import", true},
		{"POST", "/api/auth/password", true},
		{"GET", "/api/api-keys", true},
		{"POST", "/api/monitors", false},
		{"PUT", "/api/settings", false},
	}
	for _, c := range cases {
		if got := sessionOnly(c.method, c.path); got != c.want {
			t.Errorf("sessionOnly(%s %s) = %v, %v bekleniyordu", c.method, c.path, got, c.want)
		}
	}
}

// Bulgu (D-7): şifreli durum sayfasında hatalı denemeler sayfa başına da
// sayılıyor, 50 hata sayfayı herkese kapatıyordu. IP+sayfa kilidi diğer
// ziyaretçileri etkilemez (sayfa toplamı: TestPageUnlockTotalAndCookie).
func TestPagePasswordLockoutPerIP(t *testing.T) {
	pe := setupPages(t)
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "ozel", "title": "Özel", "password": "dogru-sifre"}, nil, 201)
	try := func(ip, pw string) int {
		code, _, _ := pe.rawReq("POST", "/api/public/pages/ozel/unlock",
			map[string]string{"X-Uptime": "1", "Content-Type": "application/json", "X-Forwarded-For": ip},
			map[string]string{"password": pw})
		return code
	}
	for i := 0; i < loginMaxPerIP; i++ {
		if code := try("203.0.113.5", "yanlis"); code != 401 {
			t.Fatalf("%d. hatalı deneme: %d", i+1, code)
		}
	}
	if code := try("203.0.113.5", "dogru-sifre"); code != 429 {
		t.Fatalf("kilitli IP doğru şifreyle de beklemeli: %d", code)
	}
	// Başka ziyaretçi etkilenmez.
	if code := try("203.0.113.6", "yanlis"); code != 401 {
		t.Fatalf("başka IP'nin hatalı denemesi 401 olmalı: %d", code)
	}
	if code := try("203.0.113.6", "dogru-sifre"); code != 200 {
		t.Fatalf("başka IP doğru şifreyle açabilmeli: %d", code)
	}
	// Aynı IP başka bir sayfada kilitli değil.
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "diger", "title": "Diğer", "password": "dogru-sifre"}, nil, 201)
	code, _, _ := pe.rawReq("POST", "/api/public/pages/diger/unlock",
		map[string]string{"X-Uptime": "1", "Content-Type": "application/json", "X-Forwarded-For": "203.0.113.5"},
		map[string]string{"password": "dogru-sifre"})
	if code != 200 {
		t.Fatalf("kilit sayfa başına olmalı: %d", code)
	}
}

// Bulgu (D-8): /api/push/{token} hız sınırsızdı. IP başına dakikalık sınır.
func TestPushRateLimit(t *testing.T) {
	// Sabit saat: sayaç takvim dakikasına bağlı; gerçek saatle 300 istek
	// dakika sınırını aşarsa pencere sıfırlanır ve test rastgele düşer.
	fixed := time.Date(2026, 1, 1, 12, 0, 10, 0, time.UTC)
	e := newEnv(t, func(s *Server) { s.now = func() time.Time { return fixed } })
	hdr := map[string]string{"X-Forwarded-For": "203.0.113.9"}
	for i := 0; i < pushPerMinute; i++ {
		if code, _, _ := e.rawReq("GET", "/api/push/gecersiz-token", hdr, nil); code != http.StatusNotFound {
			t.Fatalf("%d. istek: %d, 404 bekleniyordu", i+1, code)
		}
	}
	code, h, _ := e.rawReq("GET", "/api/push/gecersiz-token", hdr, nil)
	if code != http.StatusTooManyRequests || h.Get("Retry-After") == "" {
		t.Fatalf("sınır aşımında 429 + Retry-After bekleniyordu: %d %q", code, h.Get("Retry-After"))
	}
	// Başka IP etkilenmez.
	if code, _, _ := e.rawReq("GET", "/api/push/gecersiz-token", map[string]string{"X-Forwarded-For": "203.0.113.10"}, nil); code != 404 {
		t.Fatalf("başka IP: %d", code)
	}
}

// Bulgu (D-9): yaygın şifreler kabul ediliyordu.
func TestCommonPasswordRejected(t *testing.T) {
	e := newEnv(t)
	var resp struct {
		Error string `json:"error"`
	}
	if code := e.do("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "Password123"}, &resp); code != 400 {
		t.Fatalf("yaygın şifre reddedilmeli: %d %q", code, resp.Error)
	}
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	if code := e.do("POST", "/api/users", map[string]any{"username": "yeni", "role": "viewer", "password": "qwerty123"}, &resp); code != 400 {
		t.Fatalf("kullanıcı eklerken yaygın şifre reddedilmeli: %d", code)
	}
}

// GUV-O6: IPv6 /64 tek anahtar, sayfa başına toplam hata sınırı, çerez süresi.
func TestPageUnlockTotalAndCookie(t *testing.T) {
	if got := limitKey("2001:db8:1:2:aaaa::1"); got != "2001:db8:1:2::/64" {
		t.Fatalf("limitKey v6 = %q", got)
	}
	if got := limitKey("::ffff:203.0.113.5"); got != "203.0.113.5" {
		t.Fatalf("limitKey v4 eşlenmiş = %q", got)
	}
	pe := setupPages(t)
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "ozel", "title": "Özel", "password": "dogru-sifre"}, nil, 201)
	try := func(ip, pw string) (int, http.Header) {
		code, h, _ := pe.rawReq("POST", "/api/public/pages/ozel/unlock",
			map[string]string{"X-Uptime": "1", "Content-Type": "application/json", "X-Forwarded-For": ip},
			map[string]string{"password": pw})
		return code, h
	}
	// Aynı /64 içinde farklı adresler aynı sayacı paylaşır.
	for i := 0; i < loginMaxPerIP; i++ {
		if code, _ := try(fmt.Sprintf("2001:db8:5:6::%x", i+1), "yanlis"); code != 401 {
			t.Fatalf("v6 %d. deneme: %d", i+1, code)
		}
	}
	if code, _ := try("2001:db8:5:6::ffff", "dogru-sifre"); code != 429 {
		t.Fatalf("aynı /64 kilitli olmalı: %d", code)
	}
	// Önceden açmış ziyaretçinin çerezi toplam kilitte de çalışır.
	code, h := try("198.51.100.1", "dogru-sifre")
	if code != 200 {
		t.Fatalf("açma: %d", code)
	}
	var ck *http.Cookie
	for _, c := range (&http.Response{Header: h}).Cookies() {
		if c.Name == pageCookie {
			ck = c
		}
	}
	if ck == nil || !strings.Contains(ck.Value, ".") {
		t.Fatalf("çerez yok ya da bitişsiz: %+v", ck)
	}
	get := func(val string) int {
		code, _, _ := pe.rawReq("GET", "/api/public/pages/ozel", map[string]string{"Cookie": pageCookie + "=" + val}, nil)
		return code
	}
	// Dağıtık tahmin: farklı IP'lerden toplam 50 hata sayfayı açma denemelerine kapatır.
	n := loginMaxPerIP // /64'ten gelenler toplamda da sayıldı
	for i := 0; n < pageUnlockMaxPerPage; i++ {
		if code, _ := try(fmt.Sprintf("203.0.%d.%d", i/200, i%200+1), "yanlis"); code != 401 {
			t.Fatalf("dağıtık %d. deneme: %d", n+1, code)
		}
		n++
	}
	if code, _ := try("192.0.2.77", "dogru-sifre"); code != 429 {
		t.Fatalf("sayfa toplam sınırı dolunca yeni IP de beklemeli: %d", code)
	}
	if c := get(ck.Value); c != 200 {
		t.Fatalf("çerezli ziyaretçi toplam kilitte sayfayı görmeli: %d", c)
	}
	// Bitişi uydurulmuş ya da eski biçimdeki (bitişsiz) çerez geçmez.
	_, sig, _ := strings.Cut(ck.Value, ".")
	if c := get("9999999999." + sig); c != 401 {
		t.Fatalf("bitişi değiştirilmiş çerez kabul edildi: %d", c)
	}
	if c := get(sig); c != 401 {
		t.Fatalf("bitişsiz çerez kabul edildi: %d", c)
	}
	// 30 gün sonra çerez geçersiz.
	pe.advance(31 * 24 * time.Hour)
	if c := get(ck.Value); c != 401 {
		t.Fatalf("süresi geçmiş çerez kabul edildi: %d", c)
	}
}
