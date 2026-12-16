package api

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// TestRequire2FA (ÜRÜN-54): zorunluluk açıkken 2FA'sı kapalı oturum yalnız
// kurulum uçlarına erişir; API anahtarı etkilenmez; kapsam admins/all.
func TestRequire2FA(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	ed, _ := admin.newUser("editor1", store.RoleEditor, nil)
	ck := admin.newKey("CI", store.RoleEditor, 0)

	// Geçersiz değer reddedilir; off kapalıdır.
	admin.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "require_2fa": "bazen"}, nil, 400)
	admin.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "require_2fa": "admins"}, nil, 200)

	var e map[string]string
	if got := admin.do("GET", "/api/monitors", nil, &e); got != 403 || e["code"] != "two_factor_required" {
		t.Fatalf("yönetici 2FA'sız erişmemeli: %d %v", got, e)
	}
	var state struct{ User userView }
	admin.mustDo("GET", "/api/auth/state", nil, &state, 200)
	if !state.User.TwoFactorRequired {
		t.Fatalf("durumda two_factor_required yok: %+v", state.User)
	}
	// admins kipinde düzenleyici serbest; API anahtarı her zaman serbest.
	ed.mustDo("GET", "/api/monitors", nil, nil, 200)
	if code, _, _ := admin.rawReq("GET", "/api/monitors", bearer(ck.Secret), nil); code != 200 {
		t.Fatalf("API anahtarı etkilenmemeli: %d", code)
	}
	admin.mustDo("GET", "/api/auth/2fa", nil, nil, 200)
	f.enable2FA(admin, "cok-gizli-sifre")
	admin.mustDo("GET", "/api/monitors", nil, nil, 200)
	admin.mustDo("GET", "/api/auth/state", nil, &state, 200)
	if state.User.TwoFactorRequired {
		t.Fatal("2FA açıldıktan sonra zorunluluk kalkmalı")
	}

	// all: düzenleyici de kuruluma yönlenir; kapatınca serbest.
	admin.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "require_2fa": "all"}, nil, 200)
	if got := ed.do("GET", "/api/monitors", nil, &e); got != 403 || e["code"] != "two_factor_required" {
		t.Fatalf("all kipinde düzenleyici erişmemeli: %d %v", got, e)
	}
	admin.mustDo("PUT", "/api/settings", map[string]any{"backup_keep": 7, "require_2fa": "off"}, nil, 200)
	ed.mustDo("GET", "/api/monitors", nil, nil, 200)
}
