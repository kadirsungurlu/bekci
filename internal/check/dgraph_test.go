package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestDgraphCheck(t *testing.T) {
	var health, state string
	var gotTok bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("X-Dgraph-AuthToken") == "gizli" {
			gotTok = true
		}
		switch r.URL.Path {
		case "/health":
			if r.URL.RawQuery != "all" {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			if health == "503" {
				w.WriteHeader(http.StatusServiceUnavailable)
				return
			}
			w.Write([]byte(health))
		case "/z/state":
			if state == "401" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(state))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := dgraphChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return dgraphChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	zero := `,"zero_url":"` + srv.URL + `/z"`
	okh := `[{"instance":"alpha","address":"a1:7080","status":"healthy","group":"1","version":"v24.0.5"},{"instance":"alpha","address":"a2:7080","status":"healthy","group":"1","version":"v24.0.5"},{"instance":"zero","address":"z1:5080","status":"healthy","group":"0","version":"v24.0.5"}]`
	badh := `[{"instance":"alpha","address":"a1:7080","status":"healthy","version":"v24.0.5"},{"instance":"alpha","address":"a2:7080","status":"unhealthy","version":"v24.0.5"}]`
	oks := `{"groups":{"1":{"members":{"1":{"addr":"a1:7080","leader":true},"2":{"addr":"a2:7080"}}}},"zeros":{"1":{"addr":"z1:5080","leader":true}}}`
	cases := []struct {
		name, cfg, health, state string
		up                       bool
		msg                      string
	}{
		{"sağlıklı", base + `,"min_alphas":1}`, okh, oks, true, "Dgraph v24.0.5: alpha 2, zero 1 sağlıklı"},
		{"zero ile", base + zero + `}`, okh, oks, true, "grup 1"},
		{"az alpha", base + `,"min_alphas":3}`, okh, oks, false, "sağlıklı alpha 2 (en az 3)"},
		{"sağlıksız", base + `}`, badh, oks, false, "sağlıksız örnek 1 (en çok 0): alpha a2:7080"},
		{"sağlıksız izinli", base + `,"max_unhealthy":1}`, badh, oks, true, "alpha 1"},
		{"lidersiz grup", base + zero + `}`, okh, `{"groups":{"1":{"members":{"1":{"addr":"a1"}}}},"zeros":{"1":{"leader":true}}}`, false, "grup 1 lidersiz"},
		{"ölü üye", base + zero + `}`, okh, `{"groups":{"1":{"members":{"1":{"leader":true},"2":{"amDead":true}}}},"zeros":{"1":{"leader":true}}}`, false, "grup 1 ölü üye 1"},
		{"lider zero yok", base + zero + `}`, okh, `{"groups":{},"zeros":{"1":{}}}`, false, "lider Zero yok"},
		{"503", base + `}`, "503", oks, false, "HTTP 503"},
		{"boş", base + `}`, `[]`, oks, false, "okunamadı"},
		{"bozuk", base + `}`, `{}`, oks, false, "okunamadı"},
		{"bozuk state", base + zero + `}`, okh, `{}`, false, "okunamadı"},
		{"401", base + zero + `}`, okh, "401", false, "HTTP 401"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, okh, oks, false, "HTTP 404"},
	}
	for _, tc := range cases {
		health, state = tc.health, tc.state
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	health, state = okh, oks
	if r := run(base + zero + `,"token":"gizli"}`); !r.Up || !gotTok {
		t.Errorf("belirteç: up=%v tok=%v msg=%q", r.Up, gotTok, r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","zero_url":"z"}`, `{"url":"http://x","min_alphas":-1}`, `{"url":"http://x","token":"a\nb"}`} {
		if _, err := (dgraphChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
