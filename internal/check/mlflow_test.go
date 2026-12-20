package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestMLflowNormalize(t *testing.T) {
	c := mlflowChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","username":"a:b"}`, `{"url":"http://x","username":"a","password":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:5000/ ","password":"p"}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:5000"`) || strings.Contains(string(out), `"password"`) {
		t.Fatalf("%s %v", out, err)
	}
}

func TestMLflowCheck(t *testing.T) {
	health, healthCode, authOn := "OK", 200, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health":
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
		case "/version":
			if u, p, ok := r.BasicAuth(); authOn && (!ok || u != "admin" || p != "gizli") {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte("2.19.0"))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := mlflowChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return mlflowChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "2.19.0") {
		t.Fatalf("up beklendi: %+v", r)
	}
	authOn = true
	if r := run(base + `}`); !r.Up || strings.Contains(r.Message, "2.19.0") {
		t.Fatalf("kimliksiz sürüm atlanmalı, up kalmalı: %+v", r)
	}
	if r := run(base + `,"username":"admin","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "401") {
		t.Fatalf("kimlik reddi down olmalı: %+v", r)
	}
	if r := run(base + `,"username":"admin","password":"gizli"}`); !r.Up || !strings.Contains(r.Message, "2.19.0") {
		t.Fatalf("kimlikle up beklendi: %+v", r)
	}
	health, healthCode = "unhealthy", 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503 down olmalı: %+v", r)
	}
	healthCode = 200
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "beklenmedik") {
		t.Fatalf("OK dışı gövde down olmalı: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Fatalf("404 down olmalı: %+v", r)
	}
}
