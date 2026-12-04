package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// 542: iOS yönetici ekranı rolü imzalı PUT ile değiştirir; işlem kaydında cihaz adı ve Face ID notu görünür.
func TestMobileAdminRoleChangeAudit(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	var u struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/users", map[string]any{"username": "nobet", "password": "baska-gizli-sifre", "role": "viewer"}, &u, 201)
	priv, pub := newConfirmKey(t)
	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "access": "manage",
		"device_name": "iPhone 16", "confirm_key": pub})
	if st != 200 {
		t.Fatalf("giriş: %d %s", st, data)
	}
	path := fmt.Sprintf("/api/users/%d", u.ID)
	// uygulamanın gönderdiği gövde (UserUpdate): kısıtlar geri gönderilir, e-posta gönderilmez
	body, _ := json.Marshal(map[string]any{"role": "editor", "disabled": false, "all_monitors": true,
		"monitor_ids": []int64{}, "server_ids": []int64{}, "tag_rules": []any{}})
	if code, _ := admin.confirmReq("PUT", path, lr.Token, "", body); code != 428 {
		t.Fatalf("imzasız: %d", code)
	}
	now := f.s.now().Unix()
	if code, _ := admin.confirmReq("PUT", path, lr.Token, signConfirm(t, priv, "PUT", path, now, body), body); code != 200 {
		t.Fatalf("imzalı: %d", code)
	}
	var users []struct {
		ID   int64  `json:"id"`
		Role string `json:"role"`
	}
	admin.mustDo("GET", "/api/users", nil, &users, 200)
	for _, x := range users {
		if x.ID == u.ID && x.Role != "editor" {
			t.Fatalf("rol değişmedi: %s", x.Role)
		}
	}
	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit", nil, &audit, 200)
	ok := false
	for _, a := range audit {
		if strings.HasPrefix(a.Action, "user.") && strings.Contains(a.Detail, "Mobil cihaz: iPhone 16") && strings.Contains(a.Detail, "Face ID") {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("işlem kaydında cihaz adı yok: %+v", audit)
	}
}
