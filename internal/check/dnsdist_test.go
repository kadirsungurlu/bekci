package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDnsdistCheck(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-API-Key") != "k1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v1/servers/localhost" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := dnsdistChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return dnsdistChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","api_key":"k1"`
	ok := `{"daemon_type":"dnsdist","version":"1.9.7","servers":[` +
		`{"name":"a","address":"10.0.0.1:53","state":"up","pools":[""]},` +
		`{"name":"b","address":"10.0.0.2:53","state":"UP","pools":["","web"]}]}`
	oneDown := `{"version":"1.9.7","servers":[` +
		`{"name":"a","address":"10.0.0.1:53","state":"DOWN","pools":[""]},` +
		`{"name":"","address":"10.0.0.2:53","state":"down","pools":["web"]},` +
		`{"name":"c","address":"10.0.0.3:53","state":"UP","pools":["web"]}]}`
	cases := []struct {
		name, cfg, body string
		up              bool
		want            string
	}{
		{"hepsi up", base + `}`, ok, true, "dnsdist çalışıyor: 2 sunucu (1.9.7)"},
		{"down var", base + `}`, oneDown, false, "dnsdist: 2/3 sunucu çalışmıyor: a, 10.0.0.2:53"},
		{"sinir icinde", base + `,"max_down":2}`, oneDown, true, "3 sunucu, 2 çalışmıyor"},
		{"havuz", base + `,"pool":"web","max_down":1}`, oneDown, true, "2 sunucu, 1 çalışmıyor"},
		{"havuz down", base + `,"pool":"web"}`, oneDown, false, "1/2 sunucu çalışmıyor: 10.0.0.2:53"},
		{"sunucusuz", base + `,"max_down":3}`, `{"version":"2.1.4","servers":[]}`, false, "tanımlı arka uç sunucu yok"},
		{"havuz yok", base + `,"pool":"yok"}`, ok, false, "havuzunda sunucu yok: yok"},
		{"bozuk", base + `}`, `<html>`, false, "okunamadı"},
		{"anahtar yanlis", `{"url":"` + srv.URL + `","api_key":"zz"}`, ok, false, "HTTP 401"},
		{"kapali", `{"url":"http://127.0.0.1:1","api_key":"k1"}`, ok, false, ""},
	}
	for _, tc := range cases {
		body = tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x","api_key":"k"}`, `{"url":"http://x"}`, `{"url":"http://x","api_key":"k","max_down":-1}`, `{"url":"http://u:p@x","api_key":"k"}`} {
		if _, err := (dnsdistChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
