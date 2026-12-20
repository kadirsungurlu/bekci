package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCentrifugoCheck(t *testing.T) {
	var health, info string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.URL.Path == "/health" && r.Method == http.MethodGet:
			if health == "404" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(`{}`))
		case r.URL.Path == "/api/info" && r.Method == http.MethodPost:
			if r.Header.Get("X-API-Key") != "gizli" || r.Header.Get("Authorization") != "apikey gizli" {
				w.WriteHeader(http.StatusUnauthorized)
				return
			}
			w.Write([]byte(info))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := centrifugoChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return centrifugoChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	key := `,"api_key":"gizli"`
	two := `{"result":{"nodes":[{"name":"n1","version":"6.1.0","num_clients":10},{"name":"n2","version":"6.1.0","num_clients":5}]}}`
	cases := []struct {
		name, cfg, health, info string
		up                      bool
		msg                     string
	}{
		{"yalnız sağlık", base + `}`, "", two, true, "Centrifugo sağlıklı"},
		{"health 404", base + `}`, "404", two, false, "health.enabled"},
		{"bilgi", base + key + `,"min_nodes":1}`, "", two, true, "Centrifugo 6.1.0: düğüm 2, istemci 15"},
		{"az düğüm", base + key + `,"min_nodes":3}`, "", two, false, "düğüm 2 (en az 3)"},
		{"çok istemci", base + key + `,"max_clients":12}`, "", two, false, "istemci 15 (en çok 12)"},
		{"api hatası", base + key + `}`, "", `{"error":{"code":101,"message":"unauthorized"}}`, false, "API hatası 101"},
		{"bozuk", base + key + `}`, "", `{}`, false, "okunamadı"},
		{"yanlış anahtar", base + `,"api_key":"yanlis"}`, "", two, false, "HTTP 401"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, "", two, false, "HTTP 404"},
	}
	for _, tc := range cases {
		health, info = tc.health, tc.info
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_nodes":-1}`, `{"url":"http://x","api_key":"a\nb"}`} {
		if _, err := (centrifugoChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
