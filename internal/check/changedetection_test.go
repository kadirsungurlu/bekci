package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestChangedetectionNormalize(t *testing.T) {
	c := changedetectionChecker{}
	for _, bad := range []string{`{}`, `{"url":"http://x"}`, `{"url":"ftp://x","api_key":"k"}`, `{"url":"http://u:p@x","api_key":"k"}`, `{"url":"http://x?a=1","api_key":"k"}`, `{"url":"http://x","api_key":"k","max_errors":-1}`, `{"url":"http://x","api_key":"a\nb"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://cd:5000/api/v1/watch/ ","api_key":" k1 ","tag":" prod "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://cd:5000"`) || !strings.Contains(string(out), `"api_key":"k1"`) || !strings.Contains(string(out), `"tag":"prod"`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "cd:5000" {
		t.Fatalf("target %q", got)
	}
}

func TestChangedetectionCheck(t *testing.T) {
	var body, gotTag string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/v1/watch" {
			http.NotFound(w, r)
			return
		}
		if r.Header.Get("x-api-key") != "k" {
			w.WriteHeader(403)
			return
		}
		gotTag = r.URL.Query().Get("tag")
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	ok := `{"a":{"title":"Fiyat","url":"https://x/1","last_error":false},"b":{"title":"","url":"https://x/2","last_error":false}}`
	bad := `{"a":{"title":"Fiyat","url":"https://x/1","last_error":"Timeout while connecting"},"b":{"title":"","url":"https://x/2","last_error":false},"c":{"title":"Durdu","last_error":"404","paused":true}}`
	cases := []struct {
		name, body, key, tag string
		code, maxErr         int
		up                   bool
		msg                  string
	}{
		{"sorunsuz", ok, "k", "", 200, 0, true, "changedetection.io: 2 izleme sorunsuz"},
		{"hatali", bad, "k", "", 200, 0, false, "1/2 izleme hatalı: Fiyat (Timeout while connecting)"},
		{"sinir icinde", bad, "k", "", 200, 1, true, "1 hatalı (sınır 1)"},
		{"etiket", ok, "k", "prod", 200, 0, true, "2 izleme"},
		{"etiket bos", `{}`, "k", "prod", 200, 0, false, "etikete uyan"},
		{"bos", `{}`, "k", "", 200, 0, false, "etkin izleme yok"},
		{"anahtar", ok, "yanlis", "", 200, 0, false, "reddedildi (HTTP 403)"},
		{"degil", `[1]`, "k", "", 200, 0, false, "okunamadı"},
		{"500", ok, "k", "", 500, 0, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code, gotTag = tc.body, tc.code, ""
		cfg, _ := json.Marshal(ChangedetectionConfig{URL: srv.URL, APIKey: tc.key, Tag: tc.tag, MaxErrors: tc.maxErr})
		r := changedetectionChecker{}.Check(context.Background(), cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
		if tc.key == "k" && gotTag != tc.tag {
			t.Errorf("%s: tag %q", tc.name, gotTag)
		}
	}
	cfg, _ := json.Marshal(ChangedetectionConfig{URL: srv.URL + "/yanlis", APIKey: "k"})
	if r := (changedetectionChecker{}).Check(context.Background(), cfg); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %q", r.Message)
	}
	if cdError(json.RawMessage(`true`)) != "last_error" || cdError(json.RawMessage(`null`)) != "" {
		t.Error("cdError")
	}
}
