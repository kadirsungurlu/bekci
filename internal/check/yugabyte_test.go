package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestYugabyteCheck(t *testing.T) {
	var body, rep string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/health-check":
			w.WriteHeader(code)
			w.Write([]byte(body))
		case "/api/v1/tablet-replication":
			if rep == "" {
				w.WriteHeader(http.StatusNotFound)
				return
			}
			w.Write([]byte(rep))
		case "/api/v1/tablet-servers":
			w.Write([]byte(`{"":{"ybt3:9000":{"status":"DEAD","permanent_uuid":"a1"},"ybt1:9000":{"status":"ALIVE","permanent_uuid":"c3"}}}`))
		case "/eski/api/v1/health-check":
			http.Redirect(w, r, "/api/v1/health-check", http.StatusTemporaryRedirect)
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := yugabyteChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return yugabyteChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	cases := []struct {
		name, cfg, body, rep string
		code                 int
		up                   bool
		msg                  string
	}{
		{"sağlıklı", base + `}`, `{"dead_nodes":[],"most_recent_uptime":120,"under_replicated_tablets":[]}`, ``, 200, true, "kapalı düğüm 0, eksik kopyalı tablet 0"},
		{"kapalı düğüm", base + `}`, `{"dead_nodes":["a1","b2"],"most_recent_uptime":5,"under_replicated_tablets":[]}`, ``, 200, false, "kapalı düğüm 2 (en çok 0): ybt3, b2"},
		{"sınır içinde", base + `,"max_dead":1,"max_under_replicated":3}`, `{"dead_nodes":["a1"],"most_recent_uptime":5,"under_replicated_tablets":["t1","t2"]}`, ``, 200, true, "kapalı düğüm 1"},
		{"eksik kopya", base + `}`, `{"dead_nodes":[],"most_recent_uptime":5,"under_replicated_tablets":["t1"]}`, ``, 200, false, "eksik kopyalı tablet 1 (en çok 0)"},
		{"lidersiz", base + `}`, `{"dead_nodes":[],"most_recent_uptime":5,"under_replicated_tablets":[],"leaderless_tablets":["x"]}`, ``, 200, false, "lidersiz tablet 1"},
		{"çoğunluk kaybı", base + `,"max_dead":5,"max_under_replicated":100}`, `{"dead_nodes":["a1","b2"],"most_recent_uptime":5,"under_replicated_tablets":["t1"]}`, `{"leaderless_tablets":[{"table_uuid":"x","tablet_uuid":"y","reason":"No valid leader"}]}`, 200, false, "lidersiz tablet 1"},
		{"lidersiz yok", base + `}`, `{"dead_nodes":[],"most_recent_uptime":5,"under_replicated_tablets":[]}`, `{"leaderless_tablets":[]}`, 200, true, "sağlıklı"},
		{"düğüm adı", base + `}`, `{"dead_nodes":["a1","zz"],"most_recent_uptime":5,"under_replicated_tablets":[]}`, ``, 200, false, "kapalı düğüm 2 (en çok 0): ybt3, zz"},
		{"nesne lidersiz", base + `}`, `{"dead_nodes":[],"most_recent_uptime":5,"under_replicated_tablets":[],"leaderless_tablets":[{"tablet_uuid":"y"}]}`, ``, 200, false, "lidersiz tablet 1"},
		{"tserver adresi", base + `}`, `{"failed_tablets":[]}`, ``, 200, false, "yb-tserver web adresi"},
		{"hata alanı", base + `}`, `{"error":"Master is not ready"}`, ``, 503, false, "hata verdi: Master is not ready"},
		{"500", base + `}`, `boş`, ``, 500, false, "HTTP 500"},
		{"bozuk", base + `}`, `{}`, ``, 200, false, "okunamadı"},
		{"yönlendirme", `{"url":"` + srv.URL + `/eski"}`, `{"dead_nodes":[],"most_recent_uptime":1,"under_replicated_tablets":[]}`, ``, 200, true, "sağlıklı"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, ``, ``, 200, false, "HTTP 404"},
	}
	for _, tc := range cases {
		body, rep, code = tc.body, tc.rep, tc.code
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","max_dead":-1}`} {
		if _, err := (yugabyteChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
