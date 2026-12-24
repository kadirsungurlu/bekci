package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestLangfuseNormalize(t *testing.T) {
	c := langfuseChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:3000/ ","require_db":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:3000"`) || !strings.Contains(string(out), `"require_db":true`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestLangfuseCheck(t *testing.T) {
	dbDown, status := false, "OK"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/public/health" {
			w.WriteHeader(404)
			return
		}
		if dbDown && r.URL.Query().Get("failIfDatabaseUnavailable") == "true" {
			w.WriteHeader(503)
			w.Write([]byte(`{"status":"Database not available"}`))
			return
		}
		w.Write([]byte(`{"status":"` + status + `","version":"3.112.0"}`))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := langfuseChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return langfuseChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `"`
	if r := run(`{` + u + `}`); !r.Up || !strings.Contains(r.Message, "3.112.0") {
		t.Fatalf("sağlıklı olmalı: %+v", r)
	}
	dbDown = true
	if r := run(`{` + u + `}`); !r.Up {
		t.Fatalf("require_db kapalıyken up olmalı: %+v", r)
	}
	if r := run(`{` + u + `,"require_db":true}`); r.Up || !strings.Contains(r.Message, "veritabanı") {
		t.Fatalf("DB yokken down olmalı: %+v", r)
	}
	dbDown, status = false, "DEGRADED"
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "DEGRADED") {
		t.Fatalf("OK dışı durum down olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404 down olmalı: %+v", r)
	}
}

func TestLangfusePanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"http://a:3000/project/abc/traces?x=1": "http://a:3000",
		"http://a:3000/auth/sign-in":           "http://a:3000",
		"https://a/langfuse/api/public/health": "https://a/langfuse",
	} {
		raw, err := langfuseChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil || !strings.Contains(string(raw), `"url":"`+want+`"`) {
			t.Errorf("%s: %s %v", in, raw, err)
		}
	}
}

func TestLangfuseHttps(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	r := langfuseChecker{}.Check(context.Background(), json.RawMessage(`{"url":"`+strings.Replace(srv.URL, "http:", "https:", 1)+`"}`))
	if r.Up || !strings.Contains(r.Message, "düz HTTP") {
		t.Fatalf("%+v", r)
	}
}
