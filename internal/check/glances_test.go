package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGlancesNormalize(t *testing.T) {
	c := glancesChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:61208/api/4/ ","types":" MEM, ,FS* ","password":"p"}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:61208"`) || !strings.Contains(string(out), `"types":"MEM,FS*"`) || !strings.Contains(string(out), `"username":"glances"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x:61208" {
		t.Fatalf("target %q", got)
	}
}

func TestGlancesCheck(t *testing.T) {
	var body string
	code := 200
	v3 := false
	var gotUser, gotPass string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		prefix := "/api/4"
		if v3 {
			prefix = "/api/3"
		}
		switch r.URL.Path {
		case prefix + "/system":
			w.Write([]byte(`{"hostname":"web1","os_name":"Linux"}`))
		case prefix + "/alert":
			gotUser, gotPass, _ = r.BasicAuth()
			w.WriteHeader(code)
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	const none = `[]`
	const ended = `[{"begin":1,"end":5,"state":"CRITICAL","type":"MEM","max":95.2}]`
	const warn = `[{"begin":1,"end":-1,"state":"WARNING","type":"LOAD","max":3.5},{"begin":1,"end":5,"state":"CRITICAL","type":"MEM","max":95.2}]`
	const crit = `[{"begin":1,"end":-1,"state":"WARNING","type":"LOAD","max":3.5},{"begin":2,"end":-1,"state":"CRITICAL","type":"FS","max":97.04}]`
	const crit3 = `[[1,-1,"CRITICAL","MEM",96.5,90,85,0,3,[],"",""]]`
	cases := []struct {
		name, body, types string
		code              int
		v3, warnDown, up  bool
		msg               string
	}{
		{"temiz", none, "", 200, false, false, true, "Glances (web1): süren uyarı yok"},
		{"bitmis", ended, "", 200, false, false, true, "süren uyarı yok"},
		{"uyari", warn, "", 200, false, false, true, "1 uyarı: LOAD (3.5)"},
		{"uyari down", warn, "", 200, false, true, false, "Glances 1 uyarı"},
		{"kritik", crit, "", 200, false, false, false, "1 kritik uyarı: FS (97.0)"},
		{"suzgec disi", crit, "LOAD", 200, false, false, true, "1 uyarı"},
		{"suzgec onek", crit, "f*", 200, false, false, false, "kritik"},
		{"v3", crit3, "", 200, true, false, false, "1 kritik uyarı: MEM (96.5)"},
		{"v3 temiz", none, "", 200, true, false, true, "Glances v3 (web1)"},
		{"yetkisiz", none, "", 401, false, false, false, "HTTP 401"},
		{"glances degil", `{"x":1}`, "", 200, false, false, false, "okunamadı"},
		{"500", none, "", 500, false, false, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code, v3 = tc.body, tc.code, tc.v3
		cfg, _ := json.Marshal(GlancesConfig{URL: srv.URL, Username: "glances", Password: "p", Types: tc.types, WarnDown: tc.warnDown})
		r := glancesChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
		if gotUser != "glances" || gotPass != "p" {
			t.Errorf("%s: auth %q %q", tc.name, gotUser, gotPass)
		}
	}
}
