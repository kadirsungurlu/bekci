package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKeycloakNormalize(t *testing.T) {
	n, err := (keycloakChecker{}).Normalize(json.RawMessage(`{"url":"https://kc.example.com:9000/auth/health/ready","mode":"live"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c KeycloakConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://kc.example.com:9000/auth" || c.Mode != "live" {
		t.Errorf("%+v", c)
	}
	n, _ = (keycloakChecker{}).Normalize(json.RawMessage(`{"url":"http://x/"}`))
	json.Unmarshal(n, &c)
	if c.Mode != "ready" || c.URL != "http://x" {
		t.Errorf("varsayılan: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","mode":"metrics"}`}
	for _, s := range bad {
		if _, err := (keycloakChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestKeycloakCheck(t *testing.T) {
	dbUp := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/kc/health/ready":
			if dbUp {
				w.Write([]byte(`{"status":"UP","checks":[{"name":"Keycloak database connections async health check","status":"UP"}]}`))
				return
			}
			w.WriteHeader(503)
			w.Write([]byte(`{"status":"DOWN","checks":[{"name":"Keycloak database connections async health check","status":"DOWN","data":{"Failure":"x"}}]}`))
		case "/kc/health/live":
			w.Write([]byte(`{"status":"UP","checks":[]}`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (keycloakChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (keycloakChecker{}).Check(context.Background(), n)
	}
	base := `{"url":"` + srv.URL + `/kc"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "1 denetim") {
		t.Errorf("ready up: %+v", r)
	}
	if r := run(base + `,"mode":"live"}`); !r.Up {
		t.Errorf("live: %+v", r)
	}
	if r := run(base + `,"mode":"started"}`); r.Up || !strings.Contains(r.Message, "KC_HEALTH_ENABLED") {
		t.Errorf("404: %+v", r)
	}
	dbUp = false
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "database connections") || !strings.Contains(r.Message, "503") {
		t.Errorf("down: %+v", r)
	}
	if r := keycloakVerdict("ready", 200, []byte(`<html>`), 1); r.Up || !strings.Contains(r.Message, "görünmüyor") {
		t.Errorf("html: %+v", r)
	}
	// Keycloak 26.8.4 metrikler kapalıyken: veritabanı denetimi gelmez, düşse de UP.
	noDB := []byte(`{"status":"UP","checks":[{"name":"Graceful Shutdown","status":"UP"},{"name":"Keycloak Initialized","status":"UP"}]}`)
	if r := keycloakVerdict("ready", 200, noDB, 1); !r.Up || !strings.Contains(r.Message, "KC_METRICS_ENABLED") {
		t.Errorf("veritabanı denetimsiz ready: %+v", r)
	}
	if r := keycloakVerdict("live", 200, []byte(`{"status":"UP","checks":[]}`), 1); !r.Up || strings.Contains(r.Message, "KC_METRICS") {
		t.Errorf("live ipucu vermemeli: %+v", r)
	}
}
