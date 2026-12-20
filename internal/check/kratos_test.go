package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKratosNormalize(t *testing.T) {
	c := kratosChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:4434/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:4434"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x:4434" {
		t.Fatalf("target %q", got)
	}
}

func TestKratosCheck(t *testing.T) {
	mode, alive, version := "ok", true, true
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/health/alive":
			if !alive {
				w.WriteHeader(500)
			}
			w.Write([]byte(`{"status":"ok"}`))
		case "/version":
			if !version {
				http.NotFound(w, r)
				return
			}
			w.Write([]byte(`{"version":"v1.3.1"}`))
		case "/health/ready":
			switch mode {
			case "ok":
				w.Write([]byte(`{"status":"ok"}`))
			case "db":
				w.WriteHeader(503)
				w.Write([]byte(`{"errors":{"database":"failed to connect to postgres"}}`))
			case "503":
				w.WriteHeader(503)
			case "html":
				w.Write([]byte(`<html>hi</html>`))
			case "redirect":
				http.Redirect(w, r, "/login", http.StatusFound)
			}
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(u string) Result {
		raw, err := kratosChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return kratosChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode           string
		alive, version bool
		up             bool
		want           string
	}{
		{"ok", true, true, true, "Kratos hazır (sürüm v1.3.1)"},
		{"ok", true, false, true, "Kratos hazır"},
		{"db", true, true, false, "ayakta ama hazır değil (HTTP 503): database: failed to connect"},
		{"db", false, true, false, "Kratos hazır değil (HTTP 503): database"},
		{"503", true, true, false, "ayakta ama hazır değil (HTTP 503)"},
		{"503", false, true, false, "Kratos yanıtı HTTP 503"},
		{"html", true, true, false, "okunamadı"},
		{"redirect", true, true, false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode, alive, version = tc.mode, tc.alive, tc.version
		r := run(srv.URL)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s alive=%v: up=%v %q", tc.mode, tc.alive, r.Up, r.Message)
		}
	}
	if r := run(srv.URL + "/yok"); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %v %q", r.Up, r.Message)
	}
}
