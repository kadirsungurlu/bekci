package api

import (
	"fmt"
	"net/http"
	"regexp"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

var inviteLinkRe = regexp.MustCompile(`/#/davet/([A-Za-z0-9_-]+)`)

// ÜRÜN-79: davet bağlantısı. Yalnız yönetici açar; sistem e-postası yokken
// bağlantı yöneticiye döner, varken e-postayla gider; davetli kendi adını ve
// şifresini seçer, rol davettekidir; tek kullanımlık; geri alınan davet
// çalışmaz; aynı e-postaya yeni davet eskisini geçersiz kılar.
func TestUserInvite(t *testing.T) {
	mail := newFakeMail()
	e := newEnv(t, func(s *Server) { s.mailer = mail.send; s.BaseURL = "https://uptime.test" })
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	anon := &env{t: t, srv: e.srv, client: &http.Client{}}

	// Doğrulama.
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": "yanlis", "role": "viewer"}, nil, 400)
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": "a@ornek.com", "role": "patron"}, nil, 400)
	anon.mustDo("POST", "/api/users/invites", map[string]any{"email": "a@ornek.com", "role": "viewer"}, nil, 401)

	// Sistem e-postası yok: bağlantı döner, posta gitmez.
	var out struct {
		Invite store.UserInvite `json:"invite"`
		Link   string           `json:"link"`
		Mailed bool             `json:"mailed"`
	}
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": " Ayse@Ornek.com ", "role": "editor", "display_name": "Ayşe"}, &out, 201)
	if out.Mailed || !strings.HasPrefix(out.Link, "https://uptime.test/#/davet/") || out.Invite.Email != "ayse@ornek.com" {
		t.Fatalf("davet yanıtı: %+v", out)
	}
	first := inviteLinkRe.FindStringSubmatch(out.Link)[1]
	if mail.count() != 0 {
		t.Fatal("sistem e-postası yokken posta gitmemeli")
	}

	// Sistem e-postası ayarlanınca yeni davet postayla gider ve eskisini geçersiz kılar.
	var smtp store.Notification
	e.mustDo("POST", "/api/notifications", map[string]any{"name": "Posta", "type": "email", "config": map[string]any{"host": "smtp.example.com", "from": "bekci@ornek.com", "to": "ops@ornek.com", "password": "x", "username": "u"}}, &smtp, 201)
	var settings store.AppSettings
	e.mustDo("GET", "/api/settings", nil, &settings, 200)
	settings.SystemMailChannelID = smtp.ID
	e.mustDo("PUT", "/api/settings", settings, nil, 200)
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": "ayse@ornek.com", "role": "editor"}, &out, 201)
	if !out.Mailed {
		t.Fatalf("sistem e-postası varken mailed true olmalı: %+v", out)
	}
	<-mail.ch
	m := mail.sent[0]
	if m.to != "ayse@ornek.com" || !strings.Contains(m.text, out.Link) || !strings.Contains(m.html, "/#/davet/") {
		t.Fatalf("davet postası: %+v", m)
	}
	token := inviteLinkRe.FindStringSubmatch(m.text)[1]
	anon.mustDo("GET", "/api/invite/"+first, nil, nil, 404)

	var pending []store.UserInvite
	e.mustDo("GET", "/api/users/invites", nil, &pending, 200)
	if len(pending) != 1 || pending[0].Role != "editor" || pending[0].InvitedBy != "kadir" {
		t.Fatalf("bekleyen davetler: %+v", pending)
	}

	// Davet bilgisi ve kabul.
	var info map[string]any
	anon.mustDo("GET", "/api/invite/"+token, nil, &info, 200)
	if info["email"] != "ayse@ornek.com" || info["role"] != "editor" {
		t.Fatalf("davet bilgisi: %v", info)
	}
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": token, "username": "a", "password": "yeni-sifre-123"}, nil, 400)
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": token, "username": "ayse", "password": "kisa"}, nil, 400)
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": token, "username": "kadir", "password": "yeni-sifre-123"}, nil, 409)
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": token, "username": "ayse", "password": "yeni-sifre-123"}, nil, 201)
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": token, "username": "ayse2", "password": "yeni-sifre-123"}, nil, 404)

	ayse := e.loginAs("ayse", "yeni-sifre-123")
	var st map[string]any
	ayse.mustDo("GET", "/api/auth/state", nil, &st, 200)
	user, _ := st["user"].(map[string]any)
	if user["role"] != "editor" || user["must_change_password"] == true {
		t.Fatalf("davetli kullanıcı: %v", st)
	}
	ayse.mustDo("GET", "/api/users/invites", nil, nil, 403)

	// Var olan e-postaya davet 409; geri alınan davet çalışmaz.
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": "AYSE@ornek.com", "role": "viewer"}, nil, 409)
	e.mustDo("POST", "/api/users/invites", map[string]any{"email": "mehmet@ornek.com", "role": "viewer"}, &out, 201)
	<-mail.ch
	revoked := inviteLinkRe.FindStringSubmatch(out.Link)[1]
	e.mustDo("DELETE", fmt.Sprintf("/api/users/invites/%d", out.Invite.ID), nil, nil, 200)
	e.mustDo("DELETE", fmt.Sprintf("/api/users/invites/%d", out.Invite.ID), nil, nil, 404)
	anon.mustDo("POST", "/api/invite/accept", map[string]string{"token": revoked, "username": "mehmet", "password": "yeni-sifre-123"}, nil, 404)

	for _, a := range []string{"user.invite", "user.invite_revoke", "user.invite_accept"} {
		var audit []store.AuditEntry
		e.mustDo("GET", "/api/audit?action="+a, nil, &audit, 200)
		if len(audit) == 0 {
			t.Fatalf("işlem kaydı yok: %s", a)
		}
	}
}
