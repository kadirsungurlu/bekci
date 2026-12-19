package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestYARNCheck(t *testing.T) {
	var info, metrics string
	var gotAuth bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && u == "izle" && p == "gizli" {
			gotAuth = true
		}
		switch r.URL.Path {
		case "/ws/v1/cluster/info":
			w.Write([]byte(info))
		case "/ws/v1/cluster/metrics":
			if metrics == "yonlendir" {
				http.Redirect(w, r, "http://baska:8088/ws/v1/cluster/metrics", http.StatusTemporaryRedirect)
				return
			}
			w.Write([]byte(metrics))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := yarnChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return yarnChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	active := `{"clusterInfo":{"state":"STARTED","haState":"ACTIVE","resourceManagerVersion":"3.3.6"}}`
	okm := `{"clusterMetrics":{"activeNodes":3,"lostNodes":0,"unhealthyNodes":0,"appsRunning":2,"appsPending":1}}`
	cases := []struct {
		name, cfg, info, metrics string
		up                       bool
		msg                      string
	}{
		{"sağlıklı", base + `}`, active, okm, true, "YARN 3.3.6: etkin düğüm 3, sağlıksız 0, kayıp 0, çalışan uygulama 2"},
		{"sağlıksız", base + `}`, active, `{"clusterMetrics":{"activeNodes":3,"unhealthyNodes":1}}`, false, "sağlıksız düğüm 1 (en çok 0)"},
		{"kayıp", base + `,"max_lost":1}`, active, `{"clusterMetrics":{"activeNodes":3,"lostNodes":2}}`, false, "kayıp düğüm 2 (en çok 1)"},
		{"az etkin", base + `,"min_active":4}`, active, okm, false, "etkin düğüm 3 (en az 4)"},
		{"sınır içinde", base + `,"max_unhealthy":1,"max_lost":1,"min_active":3}`, active, `{"clusterMetrics":{"activeNodes":3,"lostNodes":1,"unhealthyNodes":1}}`, true, "etkin düğüm 3"},
		{"başlamadı", base + `}`, `{"clusterInfo":{"state":"INITED"}}`, okm, false, "durumu INITED"},
		{"yedek", base + `}`, `{"clusterInfo":{"state":"STARTED","haState":"STANDBY","resourceManagerVersion":"3.3.6"}}`, "yonlendir", false, "yedek (STANDBY) durumda"},
		{"yedek izinli", base + `,"allow_standby":true}`, `{"clusterInfo":{"state":"STARTED","haState":"STANDBY","resourceManagerVersion":"3.3.6"}}`, "yonlendir", true, "yedek (STANDBY) ResourceManager"},
		{"yönlendirme", base + `}`, active, "yonlendir", false, "yönlendirdi (HTTP 307)"},
		{"bozuk", base + `}`, `{}`, okm, false, "okunamadı"},
		{"bozuk metrik", base + `}`, active, `{}`, false, "okunamadı"},
		{"404", `{"url":"` + srv.URL + `/yok"}`, active, okm, false, "HTTP 404"},
	}
	for _, tc := range cases {
		info, metrics = tc.info, tc.metrics
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	info, metrics = active, okm
	if r := run(base + `,"username":"izle","password":"gizli"}`); !r.Up || !gotAuth {
		t.Errorf("Basic kimlik: up=%v auth=%v msg=%q", r.Up, gotAuth, r.Message)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x","max_lost":-1}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := (yarnChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}
