package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestListmonkNormalize(t *testing.T) {
	c := listmonkChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`,
		`{"url":"http://x","api_user":"a"}`, `{"url":"http://x","token":"t"}`, `{"url":"http://x","api_user":"a:b","token":"t"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:9000/ ","api_user":" bekci ","token":" abc "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:9000"`) || !strings.Contains(string(out), `"api_user":"bekci"`) || !strings.Contains(string(out), `"token":"abc"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x:9000" {
		t.Fatalf("target %q", got)
	}
}

func TestListmonkCheck(t *testing.T) {
	health, cfg := `{"data":true}`, `{"data":{"version":"v5.0.1","needs_restart":false}}`
	hcode := 200
	lists, lcode := `[]`, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/lm/health", "/eski/api/health":
			if r.Header.Get("Authorization") != "" {
				t.Errorf("sağlık ucuna kimlik gitmemeli")
			}
			w.WriteHeader(hcode)
			w.Write([]byte(health))
		case "/lm/api/public/lists":
			w.WriteHeader(lcode)
			w.Write([]byte(lists))
		case "/lm/api/config":
			if r.Header.Get("Authorization") != "token bekci:gizli" {
				w.WriteHeader(403)
				w.Write([]byte(`{"message":"Permission denied"}`))
				return
			}
			w.Write([]byte(cfg))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw := json.RawMessage(`{"url":"` + srv.URL + `/lm"` + extra + `}`)
		return listmonkChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		name, health, cfg, extra, want string
		hcode                          int
		up                             bool
	}{
		{"kimliksiz", `{"data":true}`, cfg, "", "Listmonk çalışıyor", 200, true},
		{"sürüm", `{"data":true}`, cfg, `,"api_user":"bekci","token":"gizli"`, "sürüm v5.0.1", 200, true},
		{"yeniden başlatma", `{"data":true}`, `{"data":{"version":"v5.0.1","needs_restart":true}}`, `,"api_user":"bekci","token":"gizli"`, "yeniden başlatma", 200, true},
		{"red", `{"data":true}`, cfg, `,"api_user":"bekci","token":"yanlis"`, "reddedildi (HTTP 403)", 200, false},
		{"data false", `{"data":false}`, cfg, "", "data false", 200, false},
		{"json değil", `<html>`, cfg, "", "Listmonk değil", 200, false},
		{"500 ileti", `{"message":"error connecting to DB"}`, cfg, "", "error connecting to DB", 500, false},
		{"502", ``, cfg, "", "HTTP 502", 502, false},
	}
	for _, tc := range cases {
		health, cfg, hcode = tc.health, tc.cfg, tc.hcode
		r := run(tc.extra)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v %q", tc.name, r.Up, r.Message)
		}
	}
	health, hcode = `{"data":true}`, 200
	// Veritabanı kapalı: sağlık ucu 200 kalır, liste ucu 400 döner.
	lcode, lists = 400, `{"message":"Error fetching lists. Please retry."}`
	if r := run(""); r.Up || !strings.Contains(r.Message, "veritabanını okuyamıyor (HTTP 400): Error fetching") {
		t.Errorf("veritabanı kapalı: %+v", r)
	}
	lcode, lists = 502, ``
	if r := run(`,"api_user":"bekci","token":"gizli"`); r.Up || !strings.Contains(r.Message, "(HTTP 502)") {
		t.Errorf("liste 502: %+v", r)
	}
	// Eski sürüm: /health ve liste ucu yok.
	raw := json.RawMessage(`{"url":"` + srv.URL + `/eski"}`)
	if r := (listmonkChecker{}).Check(context.Background(), raw); !r.Up || !strings.Contains(r.Message, "denetlenemedi (HTTP 404)") {
		t.Errorf("eski: %+v", r)
	}
	raw = json.RawMessage(`{"url":"` + srv.URL + `/yok"}`)
	if r := (listmonkChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %q", r.Message)
	}
}
