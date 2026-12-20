package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestPocketBaseNormalize(t *testing.T) {
	c := pocketbaseChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8090/pb/ "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8090/pb"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "x:8090" {
		t.Fatalf("target %q", got)
	}
}

func TestPocketBaseCheck(t *testing.T) {
	mode := "ok"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/health" {
			http.NotFound(w, r)
			return
		}
		switch mode {
		case "ok":
			w.Write([]byte(`{"message":"API is healthy.","code":200,"data":{}}`))
		case "html":
			w.Write([]byte(`<html>hi</html>`))
		case "badcode":
			w.Write([]byte(`{"message":"x","code":503,"data":{}}`))
		case "500":
			w.WriteHeader(500)
			w.Write([]byte(`{"message":"Something went wrong.","code":500,"data":{}}`))
		case "redirect":
			http.Redirect(w, r, "/login", http.StatusFound)
		}
	}))
	defer srv.Close()
	run := func(url string) Result {
		cfg, err := pocketbaseChecker{}.Normalize(json.RawMessage(`{"url":"` + url + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return pocketbaseChecker{}.Check(context.Background(), cfg)
	}
	cases := []struct {
		mode, want string
		up         bool
	}{
		{"ok", "PocketBase sağlıklı", true},
		{"html", "okunamadı", false},
		{"badcode", "sağlık kodu 503", false},
		{"500", "sağlıksız (HTTP 500): Something went wrong.", false},
		{"redirect", "yönlendirdi (HTTP 302)", false},
	}
	for _, tc := range cases {
		mode = tc.mode
		r := run(srv.URL)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: %+v", tc.mode, r)
		}
	}
	mode = "ok"
	if r := run(srv.URL + "/yok"); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Errorf("404: %+v", r)
	}
}
