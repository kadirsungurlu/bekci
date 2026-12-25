package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestZammadCheck(t *testing.T) {
	code, body := 200, ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/monitoring/health_check" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		if r.URL.Query().Get("token") != "tok" {
			w.WriteHeader(http.StatusUnauthorized)
			w.Write([]byte(`{"error":"Not authorized"}`))
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := zammadChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return zammadChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","token":"tok"`
	ok := `{"healthy":true,"message":"success","issues":[],"actions":[],"token":"tok"}`
	sick := `{"healthy":false,"message":"Channel: Email::Account in;Failed to run scheduled job 'Import Mails'","issues":["Channel: Email::Account in","Failed to run scheduled job 'Import Mails'"],"actions":[]}`
	cases := []struct {
		name, cfg, body string
		code            int
		up              bool
		want            string
	}{
		{"saglikli", base + `}`, ok, 200, true, "sağlıklı"},
		{"sorunlu", base + `}`, sick, 200, false, "2 sorun"},
		{"yok say kismi", base + `,"ignore_issues":"email::account"}`, sick, 200, false, "1 sorun"},
		{"yok say tumu", base + `,"ignore_issues":"Email::Account, import mails"}`, sick, 200, true, "2 sorun yok sayıldı"},
		{"yalniz mesaj", base + `}`, `{"healthy":false,"message":"a;b"}`, 200, false, "2 sorun"},
		{"bos sagliksiz", base + `}`, `{"healthy":false,"message":""}`, 200, false, "sağlıksız bildirdi"},
		{"belirtec yanlis", `{"url":"` + srv.URL + `","token":"x"}`, ok, 200, false, "HTTP 401"},
		{"bozuk", base + `}`, `<html>`, 200, false, "HTML sayfa"},
		{"alan yok", base + `}`, `{"message":"x"}`, 200, false, "okunamadı"},
		{"502", base + `}`, ``, 502, false, "HTTP 502"},
	}
	for _, tc := range cases {
		code, body = tc.code, tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	// 404 ve belirteç iletide görünmez
	r := run(`{"url":"` + srv.URL + `/alt","token":"gizli123"}`)
	if r.Up || !strings.Contains(r.Message, "404") || strings.Contains(r.Message, "gizli123") {
		t.Errorf("404: %+v", r)
	}
	r = run(`{"url":"http://127.0.0.1:1","token":"gizli123"}`)
	if r.Up || strings.Contains(r.Message, "gizli123") {
		t.Errorf("bağlantı hatası belirteci sızdırdı: %q", r.Message)
	}
}

func TestZammadNormalize(t *testing.T) {
	for _, bad := range []string{`{"url":"","token":"a"}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://a:b@x","token":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","token":"a b"}`} {
		if _, err := (zammadChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, err := zammadChecker{}.Normalize(json.RawMessage(`{"url":" https://z.example.com/ ","token":" t ","ignore_issues":" a ,, b "}`))
	if err != nil || !strings.Contains(string(raw), `"ignore_issues":"a, b"`) || !strings.Contains(string(raw), `"url":"https://z.example.com"`) {
		t.Errorf("normalize: %s %v", raw, err)
	}
}
