package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const gatusBody = `[
{"name":"site","group":"web","key":"web_site","results":[{"status":200,"success":true,"timestamp":"2026-12-20T10:00:00Z","conditionResults":[{"condition":"[STATUS] == 200","success":true}]}]},
{"name":"api","group":"web","key":"web_api","results":[{"status":500,"success":false,"timestamp":"2026-12-20T10:00:00Z","conditionResults":[{"condition":"[STATUS] == 200","success":false}]}]},
{"name":"db","group":"core","key":"core_db","results":[{"success":false,"timestamp":"2026-12-20T10:00:00Z","errors":["dial tcp: connection refused"]}]},
{"name":"yeni","group":"core","key":"core_yeni","results":[]}
]`

func gatusRun(t *testing.T, status int, body string, cfg map[string]any) Result {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/g/api/v1/endpoints/statuses" || r.URL.Query().Get("pageSize") != "1" {
			http.NotFound(w, r)
			return
		}
		if u, p, ok := r.BasicAuth(); cfg["username"] != nil && (!ok || u != "ben" || p != "gizli") {
			w.WriteHeader(401)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	t.Cleanup(srv.Close)
	cfg["url"] = srv.URL + "/g/"
	raw, _ := json.Marshal(cfg)
	n, err := gatusChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return gatusChecker{}.Check(context.Background(), n)
}

func TestGatus(t *testing.T) {
	cases := []struct {
		name   string
		status int
		body   string
		cfg    map[string]any
		up     bool
		msg    string
	}{
		{"iki başarısız", 200, gatusBody, map[string]any{}, false, "2/3 uç başarısız: web/api: [STATUS] == 200; core/db: dial tcp"},
		{"sınır içinde", 200, gatusBody, map[string]any{"max_failed": 2}, true, "2/3 uç başarısız (sınır 2)"},
		{"grup süzgeci", 200, gatusBody, map[string]any{"groups": "WEB"}, false, "1/2 uç başarısız: web/api"},
		{"olmayan grup", 200, gatusBody, map[string]any{"groups": "web, yok"}, false, "uç bulunamayan grup: yok"},
		{"sağlıklı", 200, `[{"name":"a","group":"","results":[{"success":false,"timestamp":"2026-12-20T09:00:00Z"},{"success":true,"timestamp":"2026-12-20T10:00:00Z"}]}]`, map[string]any{}, true, "1 uç başarılı"},
		{"sonuç yok", 200, `[]`, map[string]any{}, false, "denetlenmiş uç yok"},
		{"basic doğru", 200, gatusBody, map[string]any{"username": "ben", "password": "gizli", "max_failed": 5}, true, "sınır 5"},
		{"basic yanlış", 200, gatusBody, map[string]any{"username": "ben", "password": "x"}, false, "HTTP 401"},
		{"json değil", 200, `<html>`, map[string]any{}, false, "okunamadı"},
		{"500", 500, `x`, map[string]any{}, false, "HTTP 500"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := gatusRun(t, tc.status, tc.body, tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
}

func TestGatusNormalize(t *testing.T) {
	for _, raw := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_failed":-1}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (gatusChecker{}).Normalize(json.RawMessage(raw)); err == nil {
			t.Fatalf("%s kabul edildi", raw)
		}
	}
	n, err := gatusChecker{}.Normalize(json.RawMessage(`{"url":"http://x/","password":"p"}`))
	if err != nil || strings.Contains(string(n), `"p"`) {
		t.Fatalf("%s %v", n, err)
	}
}
