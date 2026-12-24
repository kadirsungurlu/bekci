package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMattermostCheck(t *testing.T) {
	code, body := 200, `{"status":"OK","database_status":"OK","filestore_status":"OK","ActiveSearchBackend":"database"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer tok" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path == "/api/v4/users/me" {
			w.Write([]byte(`{"id":"u1"}`))
			return
		}
		if r.URL.Path != "/api/v4/system/ping" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("get_server_status") != "true" {
			t.Errorf("get_server_status yok: %s", r.URL.RawQuery)
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := mattermostChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return mattermostChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	cases := []struct {
		name, cfg, body string
		code            int
		up              bool
		want            string
	}{
		{"saglikli", base + `}`, body, 200, true, "veritabanı ve dosya deposu OK"},
		{"belirtec", base + `,"token":"tok"}`, body, 200, true, "OK"},
		{"belirtec yanlis", base + `,"token":"x"}`, body, 200, false, "401"},
		{"db", base + `}`, `{"status":"UNHEALTHY","database_status":"UNHEALTHY","filestore_status":"OK"}`, 500, false, "veritabanı UNHEALTHY"},
		{"dosya", base + `}`, `{"status":"UNHEALTHY","database_status":"OK","filestore_status":"UNHEALTHY"}`, 500, false, "dosya deposu UNHEALTHY"},
		{"dosya yok say", base + `,"ignore_filestore":true}`, `{"status":"OK","database_status":"OK","filestore_status":"UNHEALTHY"}`, 200, true, "yok sayıldı"},
		{"ayrinti yok", base + `}`, `{"status":"OK"}`, 200, true, "bildirilmedi"},
		{"durum", base + `}`, `{"status":"UNHEALTHY"}`, 200, false, "durumu UNHEALTHY"},
		{"bos 500", base + `}`, `oops`, 500, false, "HTTP 500"},
		{"bozuk", base + `}`, `<html>`, 200, false, "okunamadı"},
		{"502", base + `}`, ``, 502, false, "HTTP 502"},
	}
	for _, tc := range cases {
		code, body = tc.code, tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	// 404: yanlış yol
	raw, _ := mattermostChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/x"}`))
	if r := (mattermostChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %q", r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://a"}`, `{"url":"http://a?x=1"}`, `{"url":"http://u:p@a"}`} {
		if _, err := (mattermostChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi değil: %s", bad)
		}
	}
}
