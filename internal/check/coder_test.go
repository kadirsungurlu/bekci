package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCoderCheck(t *testing.T) {
	body := ""
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Coder-Session-Token") != "tok-1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/v2/debug/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := coderChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return coderChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/","token":"tok-1"`
	ok := `{"healthy":true,"severity":"ok","coder_version":"v2.18.0",
		"database":{"healthy":true,"severity":"ok","warnings":[]},
		"derp":{"healthy":true,"severity":"ok","warnings":[]}}`
	warn := `{"healthy":true,"severity":"warning","coder_version":"v2.18.0",
		"database":{"healthy":true,"severity":"ok"},
		"provisioner_daemons":{"healthy":true,"severity":"warning","warnings":[{"code":"EPD01","message":"No provisioner daemons found"}]}}`
	bad := `{"healthy":false,"severity":"error",
		"database":{"healthy":false,"severity":"error","error":"ping: connection refused"},
		"derp":{"healthy":true,"severity":"warning","warnings":["region 999 slow"]},
		"websocket":{"healthy":false,"severity":"error","dismissed":true,"error":"x"}}`
	cases := []struct {
		name, cfg, body string
		code            int
		up              bool
		want            string
	}{
		{"saglikli", base + `}`, ok, 200, true, "Coder sağlıklı (v2.18.0)"},
		{"uyari", base + `}`, warn, 200, true, "uyarı: provisioner_daemons: No provisioner daemons found"},
		{"uyari down", base + `,"warn_down":true}`, warn, 200, false, "Coder uyarı veriyor: provisioner_daemons"},
		{"hata", base + `}`, bad, 200, false, "Coder sağlıksız, uyarılar da var: database: ping: connection refused; uyarı: derp: region 999 slow"},
		{"yok say", base + `,"ignore_sections":"Database, derp"}`, bad, 200, true, "Coder sağlıklı"},
		{"bolumsuz", base + `}`, `{"healthy":false,"severity":"error"}`, 200, false, "severity error"},
		{"yabanci", base + `}`, `{"status":"ok"}`, 200, false, "okunamadı"},
		{"yetki", base + `}`, ok, 403, false, "Owner"},
		{"belirtec", `{"url":"` + srv.URL + `","token":"yanlis"}`, ok, 200, false, "HTTP 401"},
	}
	for _, tc := range cases {
		body, code = tc.body, tc.code
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, cfg := range []string{`{"url":"` + srv.URL + `"}`, `{"url":"ftp://x","token":"a"}`, base + `,"ignore_sections":"foo"}`} {
		if _, err := (coderChecker{}).Normalize(json.RawMessage(cfg)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", cfg)
		}
	}
}
