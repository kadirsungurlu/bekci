package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGotenbergNormalize(t *testing.T) {
	c := gotenbergChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/g/ ","password":"p"}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/g"`) || strings.Contains(string(out), `"password"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestGotenbergCheck(t *testing.T) {
	mode, ver, auth := "ok", true, false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if auth {
			if u, p, ok := r.BasicAuth(); !ok || u != "api" || p != "gizli" {
				w.WriteHeader(401)
				return
			}
		}
		switch r.URL.Path {
		case "/g/version":
			if !ver {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte("8.20.1\n"))
			return
		case "/g/health":
		default:
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"status":"up","details":{"chromium":{"status":"up","timestamp":"t"},"libreoffice":{"status":"up","timestamp":"t"}}}`))
		case "lo":
			w.WriteHeader(503)
			w.Write([]byte(`{"status":"down","details":{"chromium":{"status":"up"},"libreoffice":{"status":"down","error":"process is not running"}}}`))
		case "statusdown":
			w.WriteHeader(503)
			w.Write([]byte(`{"status":"down","details":{}}`))
		case "503":
			w.WriteHeader(503)
			w.Write([]byte(`<html>err</html>`))
		case "html":
			w.Write([]byte(`<html>hi</html>`))
		case "redirect":
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := gotenbergChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return gotenbergChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/g"}`
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "Gotenberg 8.20.1 sağlıklı (chromium, libreoffice)"},
		{"lo", false, "Gotenberg sağlıksız (HTTP 503): libreoffice: down (process is not running)"},
		{"statusdown", false, "status down"},
		{"503", false, "Gotenberg yanıtı HTTP 503"},
		{"html", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(base)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	mode, ver = "ok", false
	if r := run(base); !r.Up || r.Message != "Gotenberg sağlıklı (chromium, libreoffice)" {
		t.Errorf("sürümsüz: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
	auth, ver = true, true
	if r := run(base); r.Up || !strings.Contains(r.Message, "401") {
		t.Errorf("kimliksiz: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/g","username":"api","password":"gizli"}`); !r.Up || !strings.Contains(r.Message, "8.20.1") {
		t.Errorf("kimlikli: %+v", r)
	}
}
