package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGiteaNormalize(t *testing.T) {
	c := giteaChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/git/ ","warn_down":true}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/git"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestGiteaCheck(t *testing.T) {
	var code int
	var body string
	ver := true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/git/api/v1/version":
			if !ver {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			w.Write([]byte(`{"version":"1.22.3"}`))
		case "/git/api/healthz":
			w.Header().Set("Content-Type", "application/health+json")
			w.WriteHeader(code)
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	const ok = `{"status":"pass","description":"Gitea: Git with a cup of tea","checks":{"cache:ping":[{"status":"pass","time":"2024-01-01T00:00:00Z"}],"database:ping":[{"status":"pass","time":"2024-01-01T00:00:00Z"}]}}`
	const dbFail = `{"status":"fail","checks":{"cache:ping":[{"status":"pass"}],"database:ping":[{"status":"fail","output":"dial tcp 127.0.0.1:5432: connect: connection refused"}]}}`
	const warn = `{"status":"warn","checks":{"cache:ping":[{"status":"warn","output":"slow"}],"database:ping":[{"status":"pass"}]}}`
	cases := []struct {
		name     string
		code     int
		body     string
		ver      bool
		warnDown bool
		up       bool
		msg      string
	}{
		{"saglikli", 200, ok, true, false, true, "Gitea/Forgejo 1.22.3 sağlıklı"},
		{"surumsuz", 200, ok, false, false, true, "Gitea/Forgejo sağlıklı"},
		{"db dustu", 500, dbFail, true, false, false, "database:ping (dial tcp"},
		{"ust fail", 500, `{"status":"fail"}`, true, false, false, "durum fail"},
		{"uyari", 200, warn, true, false, true, "uyarı: cache:ping (slow)"},
		{"uyari down", 200, warn, true, true, false, "uyarı veriyor (HTTP 200): cache:ping"},
		{"json degil", 200, `<html>`, true, false, false, "okunamadı"},
		{"502", 502, `bad gateway`, true, false, false, "HTTP 502"},
		{"pass ama 503", 503, ok, true, false, false, "HTTP 503"},
		{"yonlendirme", 302, ``, true, false, false, "yönlendirdi"},
	}
	for _, tc := range cases {
		code, body, ver = tc.code, tc.body, tc.ver
		raw, err := giteaChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `/git","warn_down":` + map[bool]string{true: "true", false: "false"}[tc.warnDown] + `}`))
		if err != nil {
			t.Fatal(err)
		}
		r := giteaChecker{}.Check(context.Background(), raw)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v %q", tc.name, r.Up, r.Message)
		}
	}
	raw, _ := giteaChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
	if r := (giteaChecker{}).Check(context.Background(), raw); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %v %q", r.Up, r.Message)
	}
}
