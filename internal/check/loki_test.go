package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func TestLokiCheck(t *testing.T) {
	ready, readyCode := "ready\n", 200
	ring := `{"shards":[{"id":"ing-1","state":"ACTIVE"},{"id":"ing-2","state":"ACTIVE"},{"id":"ing-3","state":"JOINING"}],"now":"2026-12-21T12:00:00Z"}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && (u != "izle" || p != "gizli") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/ready":
			w.WriteHeader(readyCode)
			w.Write([]byte(ready))
		case "/ring":
			if r.Header.Get("X-Scope-OrgID") != "ekip-1" {
				t.Errorf("kiracı başlığı gitmedi")
			}
			if r.Header.Get("Accept") != "application/json" {
				w.Header().Set("Content-Type", "text/html")
				w.Write([]byte("<html>"))
				return
			}
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(ring))
		case "/loki/api/v1/status/buildinfo":
			w.Header().Set("Content-Type", "application/json")
			w.Write([]byte(`{"version":"3.5.1","revision":"abc","branch":"HEAD"}`))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := lokiChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return lokiChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || r.Message != "Loki hazır; Loki sürümü 3.5.1" {
		t.Fatalf("yalın: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/ready"}`); !r.Up {
		t.Fatalf("tam ready adresi: %+v", r)
	}
	rc := base + `,"ring":"ingester","tenant":"ekip-1","username":"izle","password":"gizli"`
	want := "Loki hazır: ingester halkasında 2/3 üye ACTIVE; Loki sürümü 3.5.1; Geçişteki üyeler: ing-3 JOINING"
	if r := run(rc + `}`); !r.Up || r.Message != want {
		t.Fatalf("halka: %+v", r)
	}
	if en := i18n.Message("en", want); en != "Loki ready: 2/3 members ACTIVE in the ingester ring; Loki version 3.5.1; Members in transition: ing-3 JOINING" {
		t.Fatalf("çeviri: %q", en)
	}
	ring = `{"shards":[{"id":"ing-1","state":"ACTIVE"},{"id":"ing-2","state":"UNHEALTHY"}]}`
	bad := "Loki ingester halkasında 1/2 üye sağlıksız (sınır 0): ing-2"
	if r := run(rc + `}`); r.Up || r.Message != bad {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if en := i18n.Message("en", bad); en != "Loki ingester ring has 1/2 unhealthy members (limit 0): ing-2" {
		t.Fatalf("çeviri: %q", en)
	}
	if r := run(rc + `,"max_unhealthy":1}`); !r.Up || !strings.Contains(r.Message, "1 sağlıksız üye sınır içinde") {
		t.Fatalf("sınır içinde: %+v", r)
	}
	ring = `{"shards":[]}`
	if r := run(rc + `}`); r.Up || r.Message != "Loki ingester halkasında üye yok" {
		t.Fatalf("boş halka: %+v", r)
	}
	if r := run(base + `,"ring":"compactor","tenant":"ekip-1"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("halka yok: %+v", r)
	}
	if r := run(base + `,"username":"izle","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") || strings.Contains(r.Message, "yanlis") {
		t.Fatalf("401: %+v", r)
	}
	ready, readyCode = "Ingester not ready: waiting for 15s after being ready", 503
	if r := run(base + `}`); r.Up || r.Message != "Loki hazır değil (HTTP 503): Ingester not ready: waiting for 15s after being ready" {
		t.Fatalf("503: %+v", r)
	}
	ready, readyCode = "<html>", 200
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "Loki değil") {
		t.Fatalf("html: %+v", r)
	}
}

func TestLokiNormalize(t *testing.T) {
	for _, cfg := range []string{
		`{"url":""}`,
		`{"url":"ftp://a"}`,
		`{"url":"https://u:p@a"}`,
		`{"url":"https://a?x=1"}`,
		`{"url":"https://a","tenant":"a b"}`,
		`{"url":"https://a","password":"p"}`,
		`{"url":"https://a","ring":"querier"}`,
		`{"url":"https://a","max_unhealthy":-1}`,
	} {
		if _, err := (lokiChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("kabul edilmemeli: %s", cfg)
		}
	}
}
