package api

import (
	"context"
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestUserContacts(t *testing.T) {
	var srv *Server
	a := newEnv(t, func(s *Server) { srv = s })
	a.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var hook map[string]any
	a.mustDo("POST", "/api/notifications", map[string]any{"name": "Kanca", "type": "webhook",
		"config": map[string]any{"url": "http://127.0.0.1:1/x"}}, &hook, 201)
	hookID := int64(hook["id"].(float64))
	ed, edUser := a.newUser("nobetci", store.RoleEditor, nil)
	viewer, _ := a.newUser("izleyici", store.RoleViewer, nil)

	var got []store.UserContact
	ed.mustDo("GET", "/api/auth/contacts", nil, &got, 200)
	if got == nil || len(got) != 0 {
		t.Fatalf("başta boş liste beklenir: %#v", got)
	}

	step := func(m string, d int) map[string]any { return map[string]any{"method": m, "delay_min": d} }
	bad := []struct {
		name string
		body []map[string]any
	}{
		{"bilinmeyen yöntem", []map[string]any{step("sms", 0)}},
		{"e-posta adresi yok", []map[string]any{step("email", 0)}},
		{"kanal yok", []map[string]any{step("channel:99999", 0)}},
		{"kanal kimliği bozuk", []map[string]any{step("channel:x", 0)}},
		{"gecikme büyük", []map[string]any{step("ios", 61)}},
		{"gecikme negatif", []map[string]any{step("ios", -1)}},
		{"gecikme geriye", []map[string]any{step("ios", 10), step("webpush", 5)}},
		{"aynı yöntem", []map[string]any{step("ios", 0), step("ios", 5)}},
		{"6 adım", []map[string]any{step("ios", 0), step("webpush", 1), step("channel:1", 2), step("channel:2", 3), step("channel:3", 4), step("channel:4", 5)}},
	}
	for _, b := range bad {
		ed.mustDo("PUT", "/api/auth/contacts", b.body, nil, 400)
	}

	if err := srv.store.SetUserEmail(context.Background(), edUser.ID, "nobetci@example.com"); err != nil {
		t.Fatal(err)
	}
	ed.mustDo("PUT", "/api/auth/contacts", []map[string]any{step(" IOS ", 0), step("email", 5),
		step(fmt.Sprintf("channel:0%d", hookID), 10)}, &got, 200)
	want := []store.UserContact{{Method: "ios"}, {Method: "email", DelayMin: 5}, {Method: fmt.Sprintf("channel:%d", hookID), DelayMin: 10}}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Fatalf("kayıt: %v, beklenen %v", got, want)
	}
	got = nil
	ed.mustDo("GET", "/api/auth/contacts", nil, &got, 200)
	if fmt.Sprint(got) != fmt.Sprint(want) || got[2].ChannelID() != hookID {
		t.Fatalf("okuma: %v", got)
	}

	// Yönetici başkasınınkini okur; editör/izleyici okuyamaz; olmayan 404.
	got = nil
	a.mustDo("GET", fmt.Sprintf("/api/users/%d/contacts", edUser.ID), nil, &got, 200)
	if len(got) != 3 {
		t.Fatalf("yönetici okuması: %v", got)
	}
	viewer.mustDo("GET", fmt.Sprintf("/api/users/%d/contacts", edUser.ID), nil, nil, 403)
	a.mustDo("GET", "/api/users/99999/contacts", nil, nil, 404)

	// İzleyici kendi adımlarını yazabilir (kişisel ayar); başkasınınkine dokunmaz.
	viewer.mustDo("PUT", "/api/auth/contacts", []map[string]any{step("webpush", 0)}, nil, 200)
	got = nil
	ed.mustDo("GET", "/api/auth/contacts", nil, &got, 200)
	if len(got) != 3 {
		t.Fatalf("başkasının yazması etkiledi: %v", got)
	}

	// Boş liste siler; kullanıcı silinince adımlar da gider.
	ed.mustDo("PUT", "/api/auth/contacts", []map[string]any{}, &got, 200)
	ed.mustDo("GET", "/api/auth/contacts", nil, &got, 200)
	if len(got) != 0 {
		t.Fatalf("silinmedi: %v", got)
	}
	ed.mustDo("PUT", "/api/auth/contacts", []map[string]any{step("ios", 0)}, nil, 200)
	a.mustDo("DELETE", fmt.Sprintf("/api/users/%d", edUser.ID), nil, nil, 200)
	left, err := srv.store.UserContacts(context.Background(), edUser.ID)
	if err != nil || len(left) != 0 {
		t.Fatalf("kullanıcı silinince adımlar kalmamalı: %v %v", left, err)
	}
}

func TestUserContactsSelfTest(t *testing.T) {
	var srv *Server
	a := newEnv(t, func(s *Server) { srv = s })
	a.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var hook map[string]any
	a.mustDo("POST", "/api/notifications", map[string]any{"name": "Kanca", "type": "webhook",
		"config": map[string]any{"url": "http://127.0.0.1:1/x"}}, &hook, 201)
	hookID := int64(hook["id"].(float64))
	ed, edUser := a.newUser("nobetci", store.RoleEditor, nil)

	// Adım yoksa 400.
	ed.mustDo("POST", "/api/auth/contacts/test", map[string]any{}, nil, 400)

	if err := srv.store.SetUserEmail(context.Background(), edUser.ID, "nobetci@example.com"); err != nil {
		t.Fatal(err)
	}
	step := func(m string, d int) map[string]any { return map[string]any{"method": m, "delay_min": d} }
	ed.mustDo("PUT", "/api/auth/contacts", []map[string]any{step("webpush", 0), step("email", 5),
		step(fmt.Sprintf("channel:%d", hookID), 10)}, nil, 200)

	// Tarayıcı aboneliği yok, sistem e-postası ayarsız, kanca erişilemez: her adım
	// ayrı sonuç döner, biri düşünce diğerleri yine denenir.
	var res []contactTestResult
	ed.mustDo("POST", "/api/auth/contacts/test", map[string]any{}, &res, 200)
	if len(res) != 3 {
		t.Fatalf("3 sonuç beklenir: %+v", res)
	}
	for i, m := range []string{"webpush", "email", fmt.Sprintf("channel:%d", hookID)} {
		if res[i].Method != m || res[i].OK || res[i].Error == "" {
			t.Fatalf("%d. sonuç: %+v", i+1, res[i])
		}
	}
	if res[1].Error != "Sistem e-postası ayarlı değil (Ayarlar > Genel)" {
		t.Fatalf("e-posta hatası: %q", res[1].Error)
	}
}
