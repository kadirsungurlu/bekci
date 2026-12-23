package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTraefikNormalize(t *testing.T) {
	n, err := (traefikChecker{}).Normalize(json.RawMessage(`{"url":" https://t.example.com/traefik/ ","password":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c TraefikConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://t.example.com/traefik" || c.Mode != "api" || c.Password != "" {
		t.Errorf("%+v", c)
	}
	for _, in := range []string{"http://t:8080/dashboard", "http://t:8080/dashboard/", "http://t:8080/dashboard/#/", "http://t:8080/dashboard/#/http/routers?status=disabled"} {
		n, err := (traefikChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		var d TraefikConfig
		json.Unmarshal(n, &d)
		if d.URL != "http://t:8080" {
			t.Errorf("%s: %s", in, d.URL)
		}
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/api/overview"}`, `{"url":"http://x/ping"}`,
		`{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","mode":"zz"}`,
		`{"url":"http://x","max_errors":-1}`, `{"url":"http://x","username":"a:b"}`}
	for _, s := range bad {
		if _, err := (traefikChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const traefikOverviewSample = `{"http":{"routers":{"total":5,"warnings":1,"errors":2},"services":{"total":4,"warnings":0,"errors":0},"middlewares":{"total":3,"warnings":0,"errors":0}},
"tcp":{"routers":{"total":1,"warnings":0,"errors":0},"services":{"total":1,"warnings":0,"errors":0}},
"udp":{"routers":{"total":0,"warnings":0,"errors":0},"services":{"total":0,"warnings":0,"errors":0}},"features":{},"providers":["Docker"]}`

func TestTraefikVerdict(t *testing.T) {
	var ov traefikOverview
	if err := json.Unmarshal([]byte(traefikOverviewSample), &ov); err != nil {
		t.Fatal(err)
	}
	r := traefikVerdict(TraefikConfig{}, ov, []string{"b@docker", "a@docker"}, "yok", 1)
	if r.Up || !strings.Contains(r.Message, "2 hata") || !strings.Contains(r.Message, "http router 2") || !strings.Contains(r.Message, "a@docker, b@docker") {
		t.Errorf("%+v", r)
	}
	r = traefikVerdict(TraefikConfig{MaxErrors: 2}, ov, nil, "", 1)
	if !r.Up || r.Message != "6 yönlendirici, 5 servis; hata: http router 2" {
		t.Errorf("%+v", r)
	}
	r = traefikVerdict(TraefikConfig{MaxErrors: 2, CountWarnings: true}, ov, nil, "", 1)
	if r.Up || !strings.Contains(r.Message, "3 hata/uyarı") {
		t.Errorf("%+v", r)
	}
}

func TestTraefikCheck(t *testing.T) {
	routersHit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, _ := r.BasicAuth(); u != "admin" || p != "s" {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/ping":
			w.Write([]byte("OK"))
		case "/api/overview":
			w.Write([]byte(traefikOverviewSample))
		case "/api/http/routers":
			routersHit = r.URL.Query().Get("status") == "disabled"
			w.Write([]byte(`[{"name":"web@docker","status":"disabled","error":["service yok"]}]`))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	ck := func(cfg string) Result {
		n, err := (traefikChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (traefikChecker{}).Check(context.Background(), n)
	}
	r := ck(`{"url":"` + srv.URL + `","mode":"api_ping","username":"admin","password":"s"}`)
	if r.Up || !routersHit || !strings.Contains(r.Message, "web@docker") || !strings.Contains(r.Message, "hata: service yok") {
		t.Errorf("%+v hit=%v", r, routersHit)
	}
	r = ck(`{"url":"` + srv.URL + `","mode":"ping","username":"admin","password":"s"}`)
	if !r.Up || r.Message != "ping OK" {
		t.Errorf("%+v", r)
	}
	r = ck(`{"url":"` + srv.URL + `","username":"admin","password":"yanlis"}`)
	if r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("%+v", r)
	}
	r = ck(`{"url":"` + srv.URL + `/yok","username":"admin","password":"s"}`)
	if r.Up || !strings.Contains(r.Message, "API etkin mi") {
		t.Errorf("%+v", r)
	}
}
