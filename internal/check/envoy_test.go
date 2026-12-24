package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"
)

func TestEnvoyNormalize(t *testing.T) {
	n, err := (envoyChecker{}).Normalize(json.RawMessage(`{"url":"http://e.example.com:9901/","clusters":" a , b,a,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c EnvoyConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://e.example.com:9901" || c.Clusters != "a,b" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","clusters":"a b"}`, `{"url":"http://x","max_unhealthy":-1}`}
	for _, s := range bad {
		if _, err := (envoyChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestEnvoyCheck(t *testing.T) {
	host := func(port int, health string) string {
		return `{"address":{"socket_address":{"address":"10.0.0.1","port_value":` + strconv.Itoa(port) + `}},"health_status":` + health + `}`
	}
	ok := `{"cluster_statuses":[{"name":"web","host_statuses":[` + host(80, `{"eds_health_status":"HEALTHY"}`) + `,` +
		host(81, `{"eds_health_status":"DEGRADED"}`) + `]},{"name":"api","host_statuses":[` + host(90, `{"eds_health_status":"HEALTHY"}`) + `]}]}`
	sick := `{"cluster_statuses":[{"name":"web","host_statuses":[` + host(80, `{"failed_active_health_check":true,"eds_health_status":"HEALTHY"}`) + `,` +
		host(81, `{"failed_outlier_check":true}`) + `]},{"name":"api","host_statuses":[` + host(90, `{"eds_health_status":"UNHEALTHY"}`) + `]}]}`
	part := `{"cluster_statuses":[{"name":"web","host_statuses":[` + host(80, `{"eds_health_status":"HEALTHY"}`) + `]},{"name":"x"}]}`
	cases := []struct {
		name, ready, body string
		readyCode, code   int
		clusters          string
		max               int
		want              bool
		msg               string
	}{
		{"sağlıklı", "LIVE", ok, 200, 200, "", 0, true, "2 küme, 3 uç sağlıklı"},
		{"hazır değil", "PRE_INITIALIZING", ok, 503, 200, "", 0, false, "hazır değil (/ready): PRE_INITIALIZING"},
		{"sağlıksız", "LIVE", sick, 200, 200, "", 0, false, "3/3 uç sağlıksız (sınır 0): api/10.0.0.1:90 (eds unhealthy), web/10.0.0.1:80 (hc), web/10.0.0.1:81 (outlier)"},
		{"sınır içinde", "LIVE", sick, 200, 200, "", 3, true, "sınır içinde"},
		{"süzgeç", "LIVE", sick, 200, 200, "api", 0, false, "1/1 uç sağlıksız"},
		{"süzgeçte yok", "LIVE", ok, 200, 200, "web,z", 0, false, "kümesi bulunamadı: z"},
		{"uç yok", "LIVE", `{"cluster_statuses":[{"name":"x"}]}`, 200, 200, "", 0, false, "1 kümede hiç uç yok"},
		{"uçsuz küme süzgeçte", "LIVE", part, 200, 200, "web,x", 0, false, "Envoy kümesinde uç yok: x"},
		{"uçsuz küme süzgeç dışı", "LIVE", part, 200, 200, "web", 0, true, "1 küme, 1 uç sağlıklı"},
		{"uçsuz küme süzgeçsiz", "LIVE", part, 200, 200, "", 0, true, "2 küme, 1 uç sağlıklı; uçsuz küme: x"},
		{"başka", "LIVE", `<html>`, 200, 200, "", 0, false, "ucu gibi görünmüyor"},
		{"eski /ready", "", ok, 404, 200, "", 0, true, "sağlıklı"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/ready":
				w.WriteHeader(c.readyCode)
				w.Write([]byte(c.ready + "\n"))
			case r.URL.Path == "/clusters" && r.URL.Query().Get("format") == "json":
				w.WriteHeader(c.code)
				w.Write([]byte(c.body))
			default:
				w.WriteHeader(404)
			}
		}))
		cfg, _ := json.Marshal(EnvoyConfig{URL: srv.URL, Clusters: c.clusters, MaxUnhealthy: c.max})
		raw, err := (envoyChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (envoyChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
		assertEnglish(t, r.Message)
	}
}
