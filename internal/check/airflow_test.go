package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestAirflowNormalize(t *testing.T) {
	n, err := (airflowChecker{}).Normalize(json.RawMessage(`{"url":"https://af.example.com/","components":" Scheduler , triggerer,scheduler,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c AirflowConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://af.example.com" || c.Components != "scheduler,triggerer" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","components":"worker"}`, `{"url":"http://x","max_heartbeat_sec":-1}`, `{"url":"http://x","max_heartbeat_sec":90000}`}
	for _, s := range bad {
		if _, err := (airflowChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestAirflowPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"http://af:8080/dags/ornek/runs?state=failed": "http://af:8080",
		"http://af:8080/home":                         "http://af:8080",
		"https://x.example/airflow/dags":              "https://x.example/airflow",
		"http://af:8080/api/v2/monitor/health":        "http://af:8080",
		"http://af:8080/health":                       "http://af:8080",
		"http://af:8080/#/x":                          "http://af:8080",
	} {
		n, err := (airflowChecker{}).Normalize(json.RawMessage(`{"url":"` + in + `"}`))
		if err != nil {
			t.Errorf("%s: %v", in, err)
			continue
		}
		var c AirflowConfig
		json.Unmarshal(n, &c)
		if c.URL != want {
			t.Errorf("%s -> %s, beklenen %s", in, c.URL, want)
		}
	}
}

func airflowBody(sched string, hbAgo time.Duration, trig string) string {
	hb := time.Now().Add(-hbAgo).UTC().Format("2006-01-02T15:04:05.000000+00:00")
	q := func(s string) string {
		if s == "" {
			return "null"
		}
		return `"` + s + `"`
	}
	return fmt.Sprintf(`{"metadatabase":{"status":"healthy"},"scheduler":{"status":%s,"latest_scheduler_heartbeat":"%s"},`+
		`"triggerer":{"status":%s,"latest_triggerer_heartbeat":null},"dag_processor":{"status":null,"latest_dag_processor_heartbeat":null}}`,
		q(sched), hb, q(trig))
}

func TestAirflowCheck(t *testing.T) {
	body, v2 := "", true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if (v2 && r.URL.Path == "/api/v2/monitor/health") || (!v2 && r.URL.Path == "/health") {
			w.Write([]byte(body))
			return
		}
		http.NotFound(w, r)
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := (airflowChecker{}).Normalize(json.RawMessage(strings.ReplaceAll(cfg, "URL", srv.URL)))
		if err != nil {
			t.Fatal(err)
		}
		return (airflowChecker{}).Check(context.Background(), raw)
	}
	cases := []struct {
		name, body, cfg string
		v2, up          bool
		want            string
	}{
		{"v3 sağlıklı", airflowBody("healthy", 5*time.Second, ""), `{"url":"URL"}`, true, true, "metadatabase, scheduler;"},
		{"v2 /health", airflowBody("healthy", 5*time.Second, "healthy"), `{"url":"URL"}`, false, true, "scheduler, triggerer"},
		{"scheduler sağlıksız", airflowBody("unhealthy", 90*time.Second, ""), `{"url":"URL"}`, true, false, "scheduler (unhealthy)"},
		{"kalp atışı eski", airflowBody("healthy", 120*time.Second, ""), `{"url":"URL","max_heartbeat_sec":60}`, true, false, "son kalp atışı 120 sn"},
		{"süzgeçte kurulu değil", airflowBody("healthy", time.Second, ""), `{"url":"URL","components":"scheduler,triggerer"}`, true, false, "triggerer (kurulu değil)"},
		{"süzgeç yalnız scheduler", airflowBody("healthy", time.Second, "unhealthy"), `{"url":"URL","components":"scheduler"}`, true, true, "sağlıklı: scheduler;"},
		{"airflow değil", `{"ok":true}`, `{"url":"URL"}`, true, false, "gibi görünmüyor"},
	}
	for _, tc := range cases {
		body, v2 = tc.body, tc.v2
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v %q", tc.name, r.Up, r.Message)
		}
	}
}
