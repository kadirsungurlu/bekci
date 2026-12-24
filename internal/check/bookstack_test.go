package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestBookStackNormalize(t *testing.T) {
	c := bookstackChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/wiki/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/wiki"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestBookStackCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/wiki/status" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"database":true,"cache":true,"session":true}`))
		case "db":
			w.WriteHeader(500)
			w.Write([]byte(`{"database":false,"cache":true,"session":false}`))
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
		raw, err := bookstackChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return bookstackChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "BookStack sağlıklı"},
		{"db", false, "BookStack sağlıksız (HTTP 500): database, session"},
		{"500", false, "BookStack sunucu hatası (HTTP 500)"},
		{"html", false, "okunamadı"},
		{"other", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL + "/wiki")
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}
