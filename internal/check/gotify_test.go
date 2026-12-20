package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGotifyNormalize(t *testing.T) {
	c := gotifyChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/g/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/g"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestGotifyCheck(t *testing.T) {
	mode, ver := "ok", true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/version":
			if !ver {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(`{"version":"2.6.1","commit":"abc","buildDate":"2025-01-01"}`))
			return
		case "/g/health":
		default:
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"health":"green","database":"green"}`))
		case "db":
			w.WriteHeader(500)
			w.Write([]byte(`{"health":"orange","database":"red"}`))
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
		raw, err := gotifyChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return gotifyChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "Gotify 2.6.1 sağlıklı"},
		{"db", false, "Gotify sağlıksız (HTTP 500): health: orange; database: red"},
		{"500", false, "Gotify yanıtı HTTP 500"},
		{"html", false, "okunamadı"},
		{"other", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL + "/g")
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	mode, ver = "ok", false
	if r := run(srv.URL + "/g"); !r.Up || r.Message != "Gotify sağlıklı (veritabanı)" {
		t.Errorf("sürümsüz: %+v", r)
	}
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}
