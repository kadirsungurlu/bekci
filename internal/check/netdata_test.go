package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNetdataNormalize(t *testing.T) {
	c := netdataChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","token":"a b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:19999/api/v1/ ","names":" disk_*, ,ram_in_use "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:19999"`) || !strings.Contains(string(out), `"names":"disk_*,ram_in_use"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x:19999" {
		t.Fatalf("target %q", got)
	}
}

func TestNetdataCheck(t *testing.T) {
	var body string
	code := 200
	var gotAuth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/v1/info":
			w.Write([]byte(`{"version":"v2.1.0"}`))
		case "/api/v1/alarms":
			gotAuth = r.Header.Get("Authorization")
			w.WriteHeader(code)
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	const none = `{"hostname":"web1","status":true,"alarms":{}}`
	const warn = `{"hostname":"web1","alarms":{"system.cpu.10min_cpu_usage":{"name":"10min_cpu_usage","chart":"system.cpu","status":"WARNING","value_string":"92%"}}}`
	const crit = `{"hostname":"web1","alarms":{"system.cpu.10min_cpu_usage":{"name":"10min_cpu_usage","chart":"system.cpu","status":"WARNING","value_string":"92%"},"disk_space._.disk_space_usage":{"name":"disk_space_usage","chart":"disk_space._","status":"CRITICAL","value_string":"98%"}}}`
	const silenced = `{"hostname":"web1","alarms":{"disk_space._.disk_space_usage":{"name":"disk_space_usage","chart":"disk_space._","status":"CRITICAL","silenced":true}}}`
	cases := []struct {
		name, body, names string
		code              int
		warnDown, up      bool
		msg               string
	}{
		{"temiz", none, "", 200, false, true, "Netdata v2.1.0 (web1): tetiklenmiş uyarı yok"},
		{"uyari", warn, "", 200, false, true, "1 uyarı: system.cpu.10min_cpu_usage (92%)"},
		{"uyari down", warn, "", 200, true, false, "Netdata 1 uyarı"},
		{"kritik", crit, "", 200, false, false, "1 kritik uyarı: disk_space._.disk_space_usage (98%)"},
		{"susturulmus", silenced, "", 200, false, true, "tetiklenmiş uyarı yok"},
		{"suzgec disi", crit, "10min_*", 200, false, true, "1 uyarı"},
		{"suzgec grafik", crit, "disk_space._", 200, false, false, "kritik"},
		{"yetkisiz", none, "", 401, false, false, "HTTP 401"},
		{"netdata degil", `{"x":1}`, "", 200, false, false, "okunamadı"},
		{"500", none, "", 500, false, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code = tc.body, tc.code
		cfg, _ := json.Marshal(NetdataConfig{URL: srv.URL, Token: "abc", Names: tc.names, WarnDown: tc.warnDown})
		r := netdataChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
		if gotAuth != "Bearer abc" {
			t.Errorf("%s: auth %q", tc.name, gotAuth)
		}
	}
}
