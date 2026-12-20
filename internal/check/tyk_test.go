package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestTykNormalize(t *testing.T) {
	c := tykChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","path":"/a?b"}`, `{"url":"http://x","path":"/../x"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://x:8080/ ","path":"saglik"}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://x:8080"`) || !strings.Contains(string(out), `"path":"/saglik"`) {
		t.Fatalf("%s %v", out, err)
	}
	out, _ = c.Normalize(json.RawMessage(`{"url":"http://x","path":"/hello"}`))
	if strings.Contains(string(out), `"path"`) {
		t.Fatalf("varsayılan yol saklanmamalı: %s", out)
	}
}

func TestTykCheck(t *testing.T) {
	body, code := "", 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/hello" && r.URL.Path != "/saglik" {
			w.WriteHeader(404)
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(extra string) Result {
		raw, err := tykChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		return tykChecker{}.Check(context.Background(), raw)
	}
	cases := []struct {
		body  string
		code  int
		extra string
		up    bool
		msg   string
	}{
		{`{"status":"pass","version":"v5.8.1","details":{"redis":{"status":"pass"}}}`, 200, "", true, "sürüm v5.8.1"},
		{`{"status":"pass"}`, 200, `,"path":"/saglik"`, true, "Tyk sağlıklı"},
		{`{"status":"warn","details":{"dashboard":{"status":"warn","output":"timeout"},"redis":{"status":"pass"}}}`, 200, "", true, "uyarı: dashboard: timeout"},
		{`{"status":"warn","details":{"rpc":{"status":"warn"}}}`, 200, `,"warn_down":true`, false, "uyarıda: rpc"},
		{`{"status":"fail","details":{"redis":{"status":"fail","output":"dial tcp: refused"}}}`, 503, "", false, "sağlıksız: redis: dial tcp"},
		{`{"status":"fail"}`, 503, "", false, "Tyk sağlıksız"},
		{`yok`, 502, "", false, "HTTP 502"},
		{`yok`, 200, "", false, "okunamadı"},
		{`{"status":"pass"}`, 200, `,"path":"/baska"`, false, "HTTP 404"},
	}
	for i, tc := range cases {
		body, code = tc.body, tc.code
		r := run(tc.extra)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%d: up=%v msg=%q", i, r.Up, r.Message)
		}
	}
}
