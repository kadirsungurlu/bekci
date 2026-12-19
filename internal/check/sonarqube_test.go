package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSonarQubeCheck(t *testing.T) {
	status := `{"id":"x","version":"25.1.0","status":"UP"}`
	health := `{"health":"GREEN","causes":[]}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/system/status":
			w.Write([]byte(status))
		case "/api/system/health":
			u, _, _ := r.BasicAuth()
			if r.Header.Get("X-Sonar-Passcode") != "gizli" && u != "squ_tok" {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(health))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := sonarqubeChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return sonarqubeChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `/"}`); !r.Up || r.Message != "SonarQube 25.1.0 ayakta (UP)" {
		t.Fatalf("kimliksiz: %+v", r)
	}
	if r := run(`{"url":"` + u + `","passcode":"gizli"}`); !r.Up || !strings.Contains(r.Message, "GREEN") {
		t.Fatalf("passcode: %+v", r)
	}
	if r := run(`{"url":"` + u + `","token":"squ_tok"}`); !r.Up || !strings.Contains(r.Message, "GREEN") {
		t.Fatalf("belirteç: %+v", r)
	}
	if r := run(`{"url":"` + u + `","passcode":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 403") {
		t.Fatalf("red: %+v", r)
	}
	health = `{"health":"YELLOW","causes":[{"message":"Elasticsearch status is YELLOW"}]}`
	if r := run(`{"url":"` + u + `","passcode":"gizli"}`); !r.Up || !strings.Contains(r.Message, "Elasticsearch status is YELLOW") {
		t.Fatalf("yellow: %+v", r)
	}
	if r := run(`{"url":"` + u + `","passcode":"gizli","yellow_down":true}`); r.Up {
		t.Fatalf("yellow_down: %+v", r)
	}
	health = `{"health":"RED","causes":[],"nodes":[{"name":"app-1","health":"RED"}]}`
	if r := run(`{"url":"` + u + `","passcode":"gizli"}`); r.Up || !strings.Contains(r.Message, "düğüm app-1 RED") {
		t.Fatalf("red: %+v", r)
	}
	health = `<html>`
	if r := run(`{"url":"` + u + `","passcode":"gizli"}`); r.Up || r.Message != "SonarQube sağlık yanıtı okunamadı" {
		t.Fatalf("bozuk: %+v", r)
	}
	status = `{"id":"x","version":"25.1.0","status":"DB_MIGRATION_NEEDED"}`
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "DB_MIGRATION_NEEDED") {
		t.Fatalf("migration: %+v", r)
	}
	if r := run(`{"url":"` + u + `/yok"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://a:b@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := (sonarqubeChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
