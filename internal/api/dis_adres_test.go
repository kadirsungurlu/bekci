package api

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// hostReq isteği verilen sunucu adıyla (Host) gönderir.
func hostReq(t *testing.T, c *http.Client, method, url, host string, body any) int {
	t.Helper()
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(method, url, bytes.NewReader(b))
	req.Host = host
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Uptime", "1")
	resp, err := c.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	return resp.StatusCode
}

// BASE_URL ayarlı değilken sıfırlama bağlantısı istekteki sunucu adından
// değil, panelin yönetici oturumlarından bildiği adresten kurulur.
func TestForgotPasswordLinkBase(t *testing.T) {
	mail := newFakeMail()
	var srv *Server
	e := newEnv(t, func(s *Server) { s.mailer = mail.send; srv = s })
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("POST", "/api/auth/email", map[string]string{"password": "cok-gizli-sifre", "email": "kadir@ornek.com"}, nil, 200)
	e.mustDo("POST", "/api/users", map[string]any{"username": "ayse", "role": "viewer", "password": "gecici-sifre-1", "email": "ayse@ornek.com"}, nil, 201)
	var smtp store.Notification
	e.mustDo("POST", "/api/notifications", map[string]any{"name": "Posta", "type": "email", "config": map[string]any{"host": "smtp.example.com", "from": "bekci@ornek.com", "to": "ops@ornek.com", "password": "x", "username": "u"}}, &smtp, 201)
	var settings store.AppSettings
	e.mustDo("GET", "/api/settings", nil, &settings, 200)
	settings.SystemMailChannelID = smtp.ID
	e.mustDo("PUT", "/api/settings", settings, nil, 200)

	panel := e.srv.URL // yöneticinin kullandığı adres
	last := func() string {
		<-mail.ch
		mail.mu.Lock()
		defer mail.mu.Unlock()
		return mail.sent[len(mail.sent)-1].text
	}
	anon := &http.Client{}

	// Panelin kendi adıyla gelen istek: bağlantı o adresle.
	if c := hostReq(t, anon, "POST", panel+"/api/auth/forgot", strings.TrimPrefix(panel, "http://"), map[string]string{"login": "kadir"}); c != 200 {
		t.Fatalf("forgot: %d", c)
	}
	if text := last(); !strings.Contains(text, panel+"/#/reset/") {
		t.Fatalf("bağlantı panel adresiyle kurulmalı: %s", text)
	}

	// Bilinmeyen adla gelen istek: bağlantı yine panelin bilinen adresiyle.
	if c := hostReq(t, anon, "POST", panel+"/api/auth/forgot", "baska.example", map[string]string{"login": "kadir"}); c != 200 {
		t.Fatalf("forgot: %d", c)
	}
	if text := last(); strings.Contains(text, "baska.example") || !strings.Contains(text, panel+"/#/reset/") {
		t.Fatalf("bağlantı istekteki addan kurulmamalı: %s", text)
	}

	// Yönetici olmayan oturum adres öğretemez.
	jar, _ := cookiejar.New(nil)
	viewer := &http.Client{Jar: jar}
	if c := hostReq(t, viewer, "POST", panel+"/api/auth/login", "", map[string]string{"username": "ayse", "password": "gecici-sifre-1"}); c != 200 {
		t.Fatalf("login: %d", c)
	}
	hostReq(t, viewer, "PUT", panel+"/api/auth/preferences", "baska.example", map[string]string{"lang": "tr"})
	hostReq(t, viewer, "GET", panel+"/api/summary", "baska.example", nil)
	if c := hostReq(t, anon, "POST", panel+"/api/auth/forgot", "baska.example", map[string]string{"login": "kadir@ornek.com"}); c != 200 {
		t.Fatalf("forgot: %d", c)
	}
	if text := last(); strings.Contains(text, "baska.example") {
		t.Fatalf("izleyici oturumu adres öğretmemeli: %s", text)
	}

	// Hiç adres bilinmiyorsa posta gitmez (yanıt yine 200).
	srv.origins.mu.Lock()
	srv.origins.list = nil
	srv.origins.mu.Unlock()
	if err := srv.store.SetSettings(context.Background(), map[string]string{knownOriginsKey: "[]"}); err != nil {
		t.Fatal(err)
	}
	n := mail.count()
	if c := hostReq(t, anon, "POST", panel+"/api/auth/forgot", "baska.example", map[string]string{"login": "kadir@ornek.com"}); c != 200 {
		t.Fatalf("forgot: %d", c)
	}
	if mail.count() != n {
		t.Fatal("dış adres bilinmiyorken posta gitmemeli")
	}

	// BASE_URL her zaman önceliklidir.
	srv.BaseURL = "https://uptime.test/"
	if c := hostReq(t, anon, "POST", panel+"/api/auth/forgot", "baska.example", map[string]string{"login": "ayse"}); c != 200 {
		t.Fatalf("forgot: %d", c)
	}
	if text := last(); !strings.Contains(text, "https://uptime.test/#/reset/") {
		t.Fatalf("BASE_URL kullanılmalı: %s", text)
	}
}

// Kurulum komutundaki panel adresi e-posta bağlantılarıyla aynı kaynaktan:
// API anahtarıyla yabancı Host gönderen istek komuta kendi adresini koyamaz.
func TestProbeSetupServerBase(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("GET", "/api/monitors", nil, nil, 200) // yönetici oturumu adresi öğretir
	ck := e.newKey("otomasyon", "admin", 0)
	b, _ := json.Marshal(map[string]any{"name": "Frankfurt"})
	req, _ := http.NewRequest("POST", e.srv.URL+"/api/probes", bytes.NewReader(b))
	req.Host = "saldirgan.example"
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Authorization", "Bearer "+ck.Secret)
	resp, err := (&http.Client{}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var cp struct {
		ServerURL     string `json:"server_url"`
		DockerCommand string `json:"docker_command"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&cp); err != nil || resp.StatusCode != 201 {
		t.Fatalf("probe: %d %v", resp.StatusCode, err)
	}
	if cp.ServerURL != e.srv.URL || strings.Contains(cp.DockerCommand, "saldirgan") {
		t.Fatalf("kurulum adresi %q, komut %q", cp.ServerURL, cp.DockerCommand)
	}
}
