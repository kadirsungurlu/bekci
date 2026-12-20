package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUnleashNormalize(t *testing.T) {
	c := unleashChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:4242/unleash/ ","edge":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:4242/unleash"`) || !strings.Contains(string(out), `"edge":true`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestUnleashCheck(t *testing.T) {
	health, ready := "GOOD", "READY"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			if health != "GOOD" {
				w.WriteHeader(500)
			}
			w.Write([]byte(`{"health":"` + health + `"}`))
		case "/internal-backstage/ready":
			if ready != "READY" {
				w.WriteHeader(503)
			}
			w.Write([]byte(`{"status":"` + ready + `"}`))
		case "/moved/health":
			http.Redirect(w, r, "/health", http.StatusFound)
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := unleashChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return unleashChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `"`
	if r := run(`{` + u + `}`); !r.Up {
		t.Fatalf("sağlıklı olmalı: %+v", r)
	}
	health = "BAD"
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "BAD") || !strings.Contains(r.Message, "500") {
		t.Fatalf("BAD down olmalı: %+v", r)
	}
	if r := run(`{` + u + `,"edge":true}`); !r.Up || !strings.Contains(r.Message, "Edge") {
		t.Fatalf("Edge hazır olmalı: %+v", r)
	}
	ready = "NOT_READY"
	if r := run(`{` + u + `,"edge":true}`); r.Up || !strings.Contains(r.Message, "NOT_READY") {
		t.Fatalf("Edge hazır değilken down olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/alt"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404 down olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/moved"}`); r.Up || !strings.Contains(r.Message, "302") {
		t.Fatalf("yönlendirme down olmalı: %+v", r)
	}
}
