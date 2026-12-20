package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDirectusNormalize(t *testing.T) {
	c := directusChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8055/ ","token":" abc ","warn_down":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8055"`) || !strings.Contains(string(out), `"token":"abc"`) || !strings.Contains(string(out), `"warn_down":true`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestDirectusCheck(t *testing.T) {
	status, code := "ok", 200
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/server/health" {
			w.WriteHeader(404)
			return
		}
		gotAuth = r.Header.Get("Authorization")
		w.Header().Set("Content-Type", "application/health+json")
		if gotAuth == "Bearer yanlis" {
			w.WriteHeader(401)
			w.Write([]byte(`{"errors":[{"message":"Invalid user credentials."}]}`))
			return
		}
		w.WriteHeader(code)
		if gotAuth == "" {
			w.Write([]byte(`{"status":"` + status + `"}`))
			return
		}
		w.Write([]byte(`{"status":"` + status + `","releaseId":"11.5.1","serviceId":"x","checks":{` +
			`"database:responseTime":[{"status":"` + status + `","componentType":"datastore"}],` +
			`"cache:responseTime":[{"status":"ok","componentType":"cache"}]}}`))
	}))
	defer srv.Close()
	c := directusChecker{}
	run := func(cfg string) Result {
		raw, err := c.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return c.Check(context.Background(), raw)
	}
	plain := `{"url":"` + srv.URL + `"}`
	withTok := `{"url":"` + srv.URL + `","token":"iyi"}`

	if r := run(plain); !r.Up || r.Message != "Directus sağlıklı" || gotAuth != "" {
		t.Fatalf("ok: %+v %q", r, gotAuth)
	}
	if r := run(withTok); !r.Up || !strings.Contains(r.Message, "11.5.1") || gotAuth != "Bearer iyi" {
		t.Fatalf("ok sürüm: %+v %q", r, gotAuth)
	}
	status = "warn"
	if r := run(plain); !r.Up || r.Message != "Directus çalışıyor, uyarı var" {
		t.Fatalf("warn: %+v", r)
	}
	if r := run(withTok); !r.Up || !strings.Contains(r.Message, "database:responseTime") || strings.Contains(r.Message, "cache") {
		t.Fatalf("warn ayrıntı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `","warn_down":true}`); r.Up {
		t.Fatalf("warn_down: %+v", r)
	}
	status, code = "error", 503
	if r := run(plain); r.Up || !strings.Contains(r.Message, "HTTP 503") {
		t.Fatalf("error: %+v", r)
	}
	if r := run(withTok); r.Up || !strings.Contains(r.Message, "database:responseTime") {
		t.Fatalf("error ayrıntı: %+v", r)
	}
	status, code = "ok", 200
	if r := run(`{"url":"` + srv.URL + `","token":"yanlis"}`); r.Up || !strings.Contains(r.Message, "reddedildi") {
		t.Fatalf("401: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404: %+v", r)
	}
	notDirectus := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.Write([]byte("<html>")) }))
	defer notDirectus.Close()
	if r := run(`{"url":"` + notDirectus.URL + `"}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("html: %+v", r)
	}
}
