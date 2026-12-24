package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestOpenProjectNormalize(t *testing.T) {
	c := openprojectChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/op/ ","password":"p"}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/op"`) || !strings.Contains(string(out), `"username":"health_checks"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestOpenProjectPanoAdresi(t *testing.T) {
	for in, want := range map[string]string{
		"https://x/projects/demo/work_packages?query_id=3": "https://x",
		"https://x/op/projects/demo":                       "https://x/op",
		"https://x/op/login?back_url=%2F":                  "https://x/op",
		"https://x/health_checks/all.json":                 "https://x",
		"https://x/work_packages/details/3/overview":       "https://x",
		"https://x/my/page#a":                              "https://x",
		"https://x/projects":                               "https://x/projects",
		"https://x/projects/":                              "https://x/projects",
		"https://x/op/":                                    "https://x/op",
	} {
		if got := openprojectKok(in); got != want {
			t.Errorf("%s -> %s, beklenen %s", in, got, want)
		}
	}
}

func TestOpenProjectCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/op/health_checks/all.json" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"default":{"message":"Application is running","success":true,"time":0.0},"database":{"message":"Schema version: 1","success":true},"worker_backed_up":{"message":"ok","success":true}}`))
		case "db":
			w.WriteHeader(500)
			w.Write([]byte(`{"default":{"message":"Application is running","success":true},"database":{"message":"Failed: could not connect","success":false}}`))
		case "backed":
			w.WriteHeader(500)
			w.Write([]byte(`{"default":{"success":true,"message":"x"},"worker_backed_up":{"message":"42 jobs backed up","success":false}}`))
		case "puma":
			w.Write([]byte(`{"default":{"success":true,"message":"x"},"puma":{"message":"Backlog congested","success":false}}`))
		case "500":
			w.WriteHeader(500)
			w.Write([]byte("500 Internal Server Error"))
		case "auth":
			if u, p, ok := r.BasicAuth(); !ok || u != "health_checks" || p != "gizli" {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte(`{"default":{"message":"ok","success":true}}`))
		case "html":
			w.Write([]byte(`<html>hi</html>`))
		case "other":
			w.Write([]byte(`{"status":"ok"}`))
		case "redirect":
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := openprojectChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return openprojectChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/op"`
	cases := []struct {
		mode, cfg string
		up        bool
		want      string
	}{
		{"ok", base + `}`, true, "3 denetim"},
		{"db", base + `}`, false, "database: Failed: could not connect"},
		{"backed", base + `}`, true, "uyarı: worker_backed_up: 42 jobs"},
		{"backed", base + `,"warn_down":true}`, false, "worker_backed_up"},
		{"puma", base + `}`, true, "uyarı: puma: Backlog congested"},
		{"puma", base + `,"warn_down":true}`, false, "puma"},
		{"500", base + `}`, false, "veritabanına ulaşamıyor olabilir"},
		{"auth", base + `}`, false, "HTTP 401"},
		{"auth", base + `,"password":"gizli"}`, true, "1 denetim"},
		{"auth", base + `,"password":"yanlis"}`, false, "HTTP 401"},
		{"auth", base + `,"username":"health_checks","password":"gizli"}`, true, "1 denetim"},
		{"html", base + `}`, false, "okunamadı"},
		{"other", base + `}`, false, "okunamadı"},
		{"redirect", base + `}`, false, "yönlendirdi"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s %s: %+v", tc.mode, tc.cfg, r)
		}
	}
	mode = "ok"
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}
