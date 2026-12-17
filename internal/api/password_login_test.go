package api

import (
	"strings"
	"testing"
)

// ÜRÜN-92: yalnız SSO girişi. Bağlı yönetici yokken açılamaz; açıkken web ve
// mobil parola girişi 403 password_login_disabled; BEKCI_PASSWORD_LOGIN=1 kurtarır.
func TestOIDCOnlyPasswordLogin(t *testing.T) {
	idp := newFakeIdP(t)
	admin := newEnv(t, func(s *Server) { s.BaseURL = "" })
	admin.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	cfg := map[string]any{"enabled": true, "issuer": idp.srv.URL, "client_id": "client-1", "client_secret": "secret-1",
		"auto_provision": true, "role_claim": "groups", "admin_values": "bekci-admins", "local_login": true, "oidc_only": true}
	// SSO'ya bağlı yönetici yok: kendini kilitlemeye karşı reddedilir.
	var e struct{ Code string }
	if st := admin.do("PUT", "/api/settings/oidc", cfg, &e); st != 400 || e.Code != "oidc_admin_required" {
		t.Fatalf("bağlı yönetici yokken 400 oidc_admin_required bekleniyordu: %d %v", st, e)
	}
	cfg["oidc_only"] = false
	admin.mustDo("PUT", "/api/settings/oidc", cfg, nil, 200)
	idp.sub, idp.email, idp.username, idp.groups = "sub-a", "sso@ornek.com", "ssoadmin", []string{"bekci-admins"}
	if resp, _ := ssoLogin(t, admin.srv.URL); resp.Request.URL.Fragment != "" {
		t.Fatalf("SSO girişi: %s", resp.Request.URL)
	}
	cfg["oidc_only"] = true
	cfg["client_secret"] = "••••••"
	admin.mustDo("PUT", "/api/settings/oidc", cfg, nil, 200)

	var state map[string]any
	admin.mustDo("GET", "/api/auth/state", nil, &state, 200)
	if state["oidc"].(map[string]any)["password_login"] != false {
		t.Fatalf("giriş ekranı password_login=false olmalı: %v", state["oidc"])
	}
	creds := map[string]any{"username": "kadir", "password": "cok-gizli-sifre"}
	if st := admin.do("POST", "/api/auth/login", creds, &e); st != 403 || e.Code != "password_login_disabled" {
		t.Fatalf("web parola girişi 403 olmalı: %d %v", st, e)
	}
	st, _, data := admin.rawReq("POST", "/api/mobile/login", nil, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "device_name": "iPhone"})
	if st != 403 || !strings.Contains(string(data), "password_login_disabled") {
		t.Fatalf("mobil parola girişi 403 olmalı: %d %s", st, data)
	}
	// Kurtarma anahtarı.
	t.Setenv("BEKCI_PASSWORD_LOGIN", "1")
	admin.mustDo("POST", "/api/auth/login", creds, nil, 200)
	t.Setenv("BEKCI_PASSWORD_LOGIN", "")
	// SSO kapanınca kural kalkar (oidc_only da sıfırlanır).
	cfg["enabled"] = false
	var saved struct {
		Settings OIDCSettings `json:"settings"`
	}
	admin.mustDo("PUT", "/api/settings/oidc", cfg, &saved, 200)
	if saved.Settings.OIDCOnly {
		t.Fatal("SSO kapalıyken oidc_only kaydedilmemeli")
	}
	admin.mustDo("POST", "/api/auth/login", creds, nil, 200)
}
