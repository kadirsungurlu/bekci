package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestArgoCDCheck(t *testing.T) {
	body, ctype := "", "application/json"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer tok1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/argocd/api/v1/applications" || !strings.Contains(r.URL.Query().Get("fields")+",", "items.status.health,") {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Header().Set("Content-Type", ctype)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := argocdChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return argocdChecker{}.Check(context.Background(), raw)
	}
	app := func(name, proj, health, sync string) string {
		return `{"metadata":{"name":"` + name + `"},"spec":{"project":"` + proj + `"},"status":{"health":{"status":"` + health + `"},"sync":{"status":"` + sync + `"}}}`
	}
	base := `{"url":"` + srv.URL + `/argocd/api/v1/","token":"Bearer tok1"`
	ok := `{"metadata":{},"items":[` + app("web", "prod", "Healthy", "Synced") + `,` + app("api", "prod", "Progressing", "Synced") + `]}`
	mixed := `{"metadata":{},"items":[` + app("web", "prod", "Degraded", "Synced") + `,` +
		app("api", "prod", "Healthy", "OutOfSync") + `,` +
		app("db", "data", "Missing", "OutOfSync") + `,` +
		app("dash", "ops", "Suspended", "Synced") + `]}`
	cases := []struct {
		name, cfg, body, ctype string
		up                     bool
		want                   string
	}{
		{"saglikli", base + `}`, ok, "", true, "Argo CD çalışıyor: 2 uygulama; 1 ilerliyor"},
		{"saglıksiz", base + `}`, mixed, "", false, "Argo CD: 2/4 uygulama sağlıksız: web (Degraded), db (Missing)"},
		{"sinir icinde", base + `,"max_unhealthy":2}`, mixed, "", true, "4 uygulama; 2 sağlıksız; 1 eşitlenmemiş"},
		{"sync down", base + `,"max_unhealthy":2,"sync_down":true}`, mixed, "", false, "3/4 uygulama sağlıksız: web (Degraded), api (OutOfSync), db (Missing)"},
		{"proje", base + `,"projects":"PROD"}`, mixed, "", false, "1/2 uygulama sağlıksız: web (Degraded)"},
		{"ad onek", base + `,"names":"da*"}`, mixed, "", true, "1 uygulama"},
		{"suzgec bos", base + `,"projects":"yok"}`, ok, "", false, "süzgece uyan uygulama yok"},
		{"bos liste", base + `}`, `{"metadata":{}}`, "", true, "0 uygulama (uygulama varsa"},
		{"yetkisiz belirtec", base + `}`, `{"metadata":{"resourceVersion":"548"},"items":null}`, "", true, "belirtecin yetkisini denetleyin"},
		{"depo okunamiyor", base + `}`, `{"metadata":{},"items":[` + app("web", "p", "Healthy", "Unknown") + `,` + app("x", "p", "Unknown", "Unknown") + `]}`, "", true, "2 uygulama; 1 sağlığı bilinmiyor; 2 eşitlemesi belirsiz"},
		{"depo okunamiyor sync down", base + `,"sync_down":true}`, `{"metadata":{},"items":[` + app("web", "p", "Healthy", "Unknown") + `]}`, "", false, "web (sync Unknown)"},
		{"html", base + `}`, `<html></html>`, "text/html", false, "okunamadı"},
		{"belirtec yanlis", `{"url":"` + srv.URL + `/argocd","token":"zz"}`, ok, "", false, "HTTP 401"},
		{"yol yanlis", `{"url":"` + srv.URL + `","token":"tok1"}`, ok, "", false, "HTTP 404"},
		{"kapali", `{"url":"http://127.0.0.1:1","token":"tok1"}`, ok, "", false, ""},
	}
	for _, tc := range cases {
		body, ctype = tc.body, "application/json"
		if tc.ctype != "" {
			ctype = tc.ctype
		}
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x","token":"k"}`, `{"url":"http://x"}`, `{"url":"http://x","token":"k","max_unhealthy":-1}`, `{"url":"http://u:p@x","token":"k"}`, `{"url":"http://x","token":"a b"}`} {
		if _, err := (argocdChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
