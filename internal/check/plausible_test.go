package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPlausibleNormalize(t *testing.T) {
	c := plausibleChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/pa/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/pa"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestPlausibleCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/pa/api/health" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"postgres":"ok","clickhouse":"ok","sites_cache":"ok"}`))
		case "db":
			w.WriteHeader(500)
			w.Write([]byte(`{"postgres":"ok","clickhouse":"error","sites_cache":"not ready"}`))
		case "500":
			w.WriteHeader(500)
			w.Write([]byte(`<html>err</html>`))
		case "html":
			w.Write([]byte(`<html>hi</html>`))
		case "other":
			w.Write([]byte(`{"status":"ok"}`))
		case "redirect":
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	run := func(u string) Result {
		raw, err := plausibleChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return plausibleChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "Plausible sağlıklı"},
		{"db", false, "Plausible sağlıksız (HTTP 500): clickhouse: error; sites_cache: not ready"},
		{"500", false, "Plausible yanıtı HTTP 500"},
		{"html", false, "okunamadı"},
		{"other", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL + "/pa")
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}
