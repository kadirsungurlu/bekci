package check

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

const promBody = `# HELP up Hedef ayakta mı
# TYPE up gauge
up{job="api",instance="a:9100"} 1
up{job="api",instance="b:9100"} 0 1712345678000
up{job="db"} 1
queue_depth 42
http_requests_total{code="500",path="/x\"y"} 3.5e2
go_info{version="go1.27"} 1
temp{"quoted label"="x"} NaN
# EOF
`

func TestPromSelector(t *testing.T) {
	for _, s := range []string{"up", "up{}", `up{job="api"}`, `up{job="api", instance!="b:9100"}`, `a:b_c{x="1",}`} {
		if _, ok := parsePromSelector(s); !ok {
			t.Errorf("geçerli sayılmalı: %s", s)
		}
	}
	for _, s := range []string{"", "1up", `up{job=api}`, `up{job="api"`, `up{job=~"a.*"}`, `up x`, `{job="a"}`} {
		if _, ok := parsePromSelector(s); ok {
			t.Errorf("geçersiz sayılmalı: %s", s)
		}
	}
}

func TestEvalProm(t *testing.T) {
	cases := []struct {
		sel, op, exp string
		ok           bool
		msg          string
	}{
		{`up{job="db"}`, "==", "1", true, ""},
		{`up{job="api"}`, "==", "1", false, "1/2 seri"},
		{`up{job="api",instance!="b:9100"}`, "==", "1", true, ""},
		{`up`, ">=", "0", true, ""},
		{`queue_depth`, "<", "100", true, ""},
		{`queue_depth`, ">", "100", false, "1/1 seri"},
		{`http_requests_total{code="500",path="/x\"y"}`, "<=", "350", true, ""},
		{`http_requests_total{code="404"}`, "==", "0", false, "bulunamadı"},
		{`nope`, "==", "1", false, "bulunamadı"},
		{`temp`, "==", "0", false, "1/1 seri"},
		{`temp`, "!=", "0", true, ""},
	}
	for _, c := range cases {
		ok, msg := evalProm([]byte(promBody), c.sel, c.op, c.exp)
		if ok != c.ok || !strings.Contains(msg, c.msg) {
			t.Errorf("%s %s %s: ok=%v msg=%q", c.sel, c.op, c.exp, ok, msg)
		}
		if strings.Contains(msg, "42") || strings.Contains(msg, "350 ") {
			t.Errorf("ileti gerçek değeri sızdırmamalı: %q", msg)
		}
	}
}

func TestHTTPPrometheus(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; version=0.0.4")
		w.Write([]byte(promBody))
	}))
	defer srv.Close()
	if r := run(t, "http", map[string]any{"url": srv.URL, "prom_metric": `up{job="db"}`, "prom_op": "==", "prom_value": "1"}); !r.Up {
		t.Fatalf("up olmalı: %s", r.Message)
	}
	if r := run(t, "http", map[string]any{"url": srv.URL, "prom_metric": `queue_depth`, "prom_op": ">", "prom_value": "100"}); r.Up || !strings.Contains(r.Message, "Prometheus") {
		t.Fatalf("down olmalı: %+v", r)
	}
	for _, bad := range []map[string]any{
		{"prom_metric": `up{`, "prom_value": "1"},
		{"prom_metric": `up`, "prom_op": "contains", "prom_value": "1"},
		{"prom_metric": `up`, "prom_value": "abc"},
		{"prom_metric": `up`, "prom_value": "1", "method": "HEAD"},
	} {
		bad["url"] = srv.URL
		raw, _ := json.Marshal(bad)
		if _, err := (httpChecker{}).Normalize(raw); err == nil {
			t.Errorf("hata beklenirdi: %v", bad)
		}
	}
}
