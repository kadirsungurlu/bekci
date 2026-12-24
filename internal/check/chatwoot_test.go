package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChatwootNormalize(t *testing.T) {
	c := chatwootChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" https://x/destek/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://x/destek"`) {
		t.Fatalf("%s %v", out, err)
	}
	for in, want := range map[string]string{
		"https://x/app/accounts/1/conversations/5?messageId=3": `"url":"https://x"`,
		"https://x/super_admin/sign_in":                        `"url":"https://x"`,
		"https://x/destek/app/login":                           `"url":"https://x/destek"`,
		"https://x/api":                                        `"url":"https://x"`,
	} {
		if o, err := c.Normalize(json.RawMessage(`{"url":"` + in + `"}`)); err != nil || !strings.Contains(string(o), want) {
			t.Errorf("%s -> %s %v", in, o, err)
		}
	}
	if got := c.Target(out); got != "x" {
		t.Fatalf("target %q", got)
	}
}

func TestChatwootCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/destek/public/api/v1/inboxes/bekci-denetim" {
			if mode == "bayat" {
				w.WriteHeader(404)
				w.Write([]byte(`{"status":404,"error":"Not Found"}`))
			} else {
				w.WriteHeader(500)
			}
			return
		}
		if r.URL.Path != "/destek/api" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"version":"4.1.0","timestamp":"2026-12-20 12:00:00","queue_services":"ok","data_services":"ok"}`))
		case "db":
			w.Write([]byte(`{"version":"4.1.0","queue_services":"failing","data_services":"ok"}`))
		case "bayat", "pg":
			w.Write([]byte(`{"version":"4.21.0","queue_services":"ok","data_services":"failing"}`))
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
		raw, err := chatwootChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return chatwootChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		mode string
		up   bool
		want string
	}{
		{"ok", true, "Chatwoot 4.1.0 sağlıklı"},
		{"db", false, "Chatwoot sağlıksız (HTTP 200): queue_services (Redis)"},
		{"bayat", true, "Chatwoot 4.21.0 sağlıklı (Redis, PostgreSQL)"},
		{"pg", false, "Chatwoot sağlıksız (HTTP 200): data_services (PostgreSQL)"},
		{"500", false, "Chatwoot yanıtı HTTP 500"},
		{"html", false, "okunamadı"},
		{"other", false, "okunamadı"},
		{"redirect", false, "yönlendirdi (HTTP 302)"},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL + "/destek")
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}
