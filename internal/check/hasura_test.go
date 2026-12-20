package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestHasuraNormalize(t *testing.T) {
	c := hasuraChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8080/ ","strict":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8080"`) || !strings.Contains(string(out), `"strict":true`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestHasuraCheck(t *testing.T) {
	inconsistent, dbDown, version := false, false, true
	var gotStrict string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/healthz":
			gotStrict = r.URL.Query().Get("strict")
			switch {
			case dbDown:
				w.WriteHeader(500)
				w.Write([]byte("ERROR"))
			case inconsistent && gotStrict == "true":
				w.WriteHeader(500)
				w.Write([]byte("ERROR: inconsistent objects in schema"))
			case inconsistent:
				w.Write([]byte("WARN: inconsistent objects in schema"))
			default:
				w.Write([]byte("OK"))
			}
		case "/v1/version":
			if !version {
				w.WriteHeader(404)
				return
			}
			w.Write([]byte(`{"version":"v2.40.0"}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := hasuraChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return hasuraChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "v2.40.0") || gotStrict != "" {
		t.Fatalf("up beklendi: %+v strict=%q", r, gotStrict)
	}
	version = false
	if r := run(base + `}`); !r.Up || strings.Contains(r.Message, "sürüm") {
		t.Fatalf("sürümsüz up beklendi: %+v", r)
	}
	version = true
	inconsistent = true
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "tutarsız") {
		t.Fatalf("katı değilken tutarsız meta veri up + uyarı olmalı: %+v", r)
	}
	if r := run(base + `,"strict":true}`); r.Up || !strings.Contains(r.Message, "tutarsız") || gotStrict != "true" {
		t.Fatalf("katı kipte tutarsız meta veri down olmalı: %+v strict=%q", r, gotStrict)
	}
	inconsistent, dbDown = false, true
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "500") {
		t.Fatalf("500 down olmalı: %+v", r)
	}
	dbDown = false
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404 down olmalı: %+v", r)
	}
}
