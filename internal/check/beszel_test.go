package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBeszelCheck(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/bz/api/collections/users/auth-with-password":
			b, _ := io.ReadAll(r.Body)
			var in map[string]string
			json.Unmarshal(b, &in)
			if r.Method != http.MethodPost || in["identity"] != "a@b.c" || in["password"] != "gizli" {
				w.WriteHeader(http.StatusBadRequest)
				w.Write([]byte(`{"code":400,"message":"Failed to authenticate."}`))
				return
			}
			w.Write([]byte(`{"token":"tok1","record":{}}`))
		case "/bz/api/collections/systems/records":
			if r.Header.Get("Authorization") != "tok1" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(body))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := beszelChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return beszelChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/bz/","username":"a@b.c","password":"gizli"`
	ok := `{"page":1,"items":[{"name":"web1","host":"10.0.0.1","status":"up"},{"name":"db1","host":"10.0.0.2","status":"up"}]}`
	mixed := `{"items":[{"name":"web1","status":"down"},{"name":"","host":"10.0.0.9","status":"down"},` +
		`{"name":"db1","status":"pending"},{"name":"db-eski","status":"paused"},{"name":"DB2","status":"up"}]}`
	cases := []struct {
		name, cfg, body string
		up              bool
		want            string
	}{
		{"hepsi calisiyor", base + `}`, ok, true, "Beszel çalışıyor: 2 sistem"},
		{"calismayan", base + `}`, mixed, false, "Beszel: 2/4 sistem çalışmıyor: web1, 10.0.0.9"},
		{"sinir icinde", base + `,"max_down":2}`, mixed, true, "4 sistem, 2 çalışmıyor, 1 bekliyor, 1 duraklatılmış"},
		{"onek", base + `,"names":"DB*"}`, mixed, true, "2 sistem, 0 çalışmıyor, 1 bekliyor, 1 duraklatılmış"},
		{"ad", base + `,"names":"web1, x"}`, mixed, false, "1/1 sistem çalışmıyor: web1"},
		{"suzgec bos", base + `,"names":"yok"}`, ok, false, "süzgece uyan sistem yok"},
		{"bos liste", base + `}`, `{"items":[]}`, false, "gördüğü sistem yok"},
		{"bozuk", base + `}`, `<html>`, false, "okunamadı"},
		{"baska json", base + `}`, `{"items":[{"name":"x"}]}`, false, "okunamadı"},
		{"parola yanlis", `{"url":"` + srv.URL + `/bz","username":"a@b.c","password":"zz"}`, ok, false, "HTTP 400"},
		{"yol yanlis", `{"url":"` + srv.URL + `","username":"a@b.c","password":"gizli"}`, ok, false, "HTTP 404"},
		{"kapali", `{"url":"http://127.0.0.1:1","username":"a","password":"b"}`, ok, false, ""},
	}
	for _, tc := range cases {
		body = tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	if tok, _ := beszelAuthVerdict(200, []byte(`{"x":1}`)); tok != "" {
		t.Error("belirteçsiz yanıt kabul edildi")
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x","username":"a","password":"b"}`, `{"url":"http://x","username":"a"}`, `{"url":"http://x","username":"a","password":"b","max_down":-1}`, `{"url":"http://u:p@x","username":"a","password":"b"}`} {
		if _, err := (beszelChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
