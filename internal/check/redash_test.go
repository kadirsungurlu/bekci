package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedashCheck(t *testing.T) {
	status, rq := "", ""
	statusCode, rqCode := 200, 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Key rk1" {
			w.Header().Set("Location", "/login")
			w.WriteHeader(http.StatusFound)
			return
		}
		switch r.URL.Path {
		case "/rd/status.json":
			w.WriteHeader(statusCode)
			w.Write([]byte(status))
		case "/rd/api/admin/queries/rq_status":
			w.WriteHeader(rqCode)
			w.Write([]byte(rq))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := redashChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return redashChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/rd/status.json","api_key":"rk1"`
	okStatus := `{"version":"10.1.0","workers":[],"redis_used_memory":1048576,"redis_used_memory_human":"1.00M","manager":{"outdated_queries_count":"3"}}`
	celery := `{"version":"8.0.0","redis_used_memory":5,"manager":{"queues":{"queries":{"size":7},"scheduled_queries":{"size":2}}}}`
	rqOK := `{"queues":{"default":{"queued":4},"queries":{"queued":12}},"workers":[{"name":"w1","state":"idle"},{"name":"w2","state":"busy"}]}`
	rqNone := `{"queues":{"default":{"queued":0}},"workers":[]}`
	cases := []struct {
		name, cfg, status, rq string
		sc, rc                int
		up                    bool
		want                  string
	}{
		{"sağlıklı", base + `}`, okStatus, "", 200, 200, true, "Redash 10.1.0 sağlıklı (Redis 1.00M), güncel olmayan sorgu 3"},
		{"anahtar", `{"url":"` + srv.URL + `/rd","api_key":"x"}`, okStatus, "", 200, 200, false, "geçersiz: giriş sayfasına yönlendirdi"},
		{"pano adresi", `{"url":"` + srv.URL + `/rd/dashboards/1-ozet?p_w=1#x","api_key":"rk1"}`, okStatus, "", 200, 200, true, "sağlıklı"},
		{"sorgu adresi", `{"url":"` + srv.URL + `/rd/queries/3/source#table","api_key":"rk1"}`, okStatus, "", 200, 200, true, "sağlıklı"},
		{"500", base + `}`, "err", "", 500, 200, false, "veritabanı ya da Redis"},
		{"redash değil", base + `}`, `{"ok":true}`, "", 200, 200, false, "Redash değil"},
		{"redis yok", base + `}`, `{"version":"10.1.0"}`, "", 200, 200, false, "Redis bilgisi yok"},
		{"çalışanlar", base + `,"workers":true,"max_queue":20}`, okStatus, rqOK, 200, 200, true, "2 çalışan, kuyrukta 16 iş"},
		{"çalışan yok", base + `,"workers":true}`, okStatus, rqNone, 200, 200, false, "0 çalışan var, en az 1 gerekli"},
		{"en az 3", base + `,"workers":true,"min_workers":3}`, okStatus, rqOK, 200, 200, false, "2 çalışan var, en az 3"},
		{"kuyruk", base + `,"max_queue":10}`, okStatus, rqOK, 200, 200, false, "kuyrukta 16 iş bekliyor (sınır 10, en dolu queries)"},
		{"celery kuyruk", base + `,"workers":true,"max_queue":5}`, celery, "", 200, 404, false, "kuyrukta 9 iş bekliyor"},
		{"celery sağlıklı", base + `,"workers":true}`, celery, "", 200, 404, true, "çalışan sayısı okunamadı"},
		{"rq hata", base + `,"workers":true}`, okStatus, "", 200, 403, false, "çalışan durumu alınamadı (HTTP 403)"},
	}
	for _, tc := range cases {
		status, rq, statusCode, rqCode = tc.status, tc.rq, tc.sc, tc.rc
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://a"}`, `{"url":"http://a"}`, `{"url":"http://a?x=1","api_key":"k"}`, `{"url":"http://a","api_key":"a b"}`, `{"url":"http://a","api_key":"k","max_queue":-1}`} {
		if _, err := (redashChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
