package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Yönetici şifre sıfırlaması: mobil cihazlar hep, API anahtarları revoke_keys
// ile iptal edilir; şifre değişimi bekleyen hesabın anahtarı 403 alır.
func TestAdminPasswordResetRevokes(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	ed, eu := admin.newUser("editor-sifre", store.RoleEditor, nil)
	key := ed.newKey("betik", store.RoleEditor, 0)
	st, ml, body := admin.mobileLogin(f, map[string]any{"username": "editor-sifre", "password": "kalici-sifre-1", "device_name": "Telefon"})
	if st != 200 || ml.Token == "" {
		t.Fatalf("mobil giriş: %d %s", st, body)
	}
	if code, _, _ := admin.rawReq("GET", "/api/monitors", bearer(key.Secret), nil); code != 200 {
		t.Fatalf("anahtar sıfırlamadan önce: %d", code)
	}
	reset := fmt.Sprintf("/api/users/%d/password", eu.ID)

	// Anahtarlar korunur ama şifre değişene kadar çalışmaz; mobil cihaz kapanır.
	admin.mustDo("POST", reset, map[string]any{"password": "gecici-sifre-2", "revoke_keys": false}, nil, 200)
	code, _, data := admin.rawReq("GET", "/api/monitors", bearer(key.Secret), nil)
	if code != 403 || !strings.Contains(string(data), "password_change_required") {
		t.Errorf("şifre değişimi bekleyen anahtar: %d %s, 403 password_change_required bekleniyordu", code, data)
	}
	if code, _, _ := admin.rawReq("GET", "/metrics", bearer(key.Secret), nil); code != 401 {
		t.Errorf("şifre değişimi bekleyen anahtarla /metrics: %d, 401 bekleniyordu", code)
	}
	if code, _ := admin.mobile("GET", "/api/mobile/home", ml.Token, nil); code != 401 {
		t.Errorf("sıfırlamadan sonra mobil belirteç: %d, 401 bekleniyordu", code)
	}
	c := admin.loginAs("editor-sifre", "gecici-sifre-2")
	c.mustDo("POST", "/api/auth/password", map[string]string{"current": "gecici-sifre-2", "new": "kalici-sifre-3"}, nil, 200)
	if code, _, _ := admin.rawReq("GET", "/api/monitors", bearer(key.Secret), nil); code != 200 {
		t.Errorf("şifre değiştikten sonra korunan anahtar: %d, 200 bekleniyordu", code)
	}

	// Varsayılan: anahtarlar iptal.
	admin.mustDo("POST", reset, map[string]any{"password": "gecici-sifre-4"}, nil, 200)
	if code, _, _ := admin.rawReq("GET", "/api/monitors", bearer(key.Secret), nil); code != 401 {
		t.Errorf("varsayılan sıfırlamadan sonra anahtar: %d, 401 bekleniyordu", code)
	}
}
