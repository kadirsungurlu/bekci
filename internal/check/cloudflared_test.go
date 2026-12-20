package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCloudflaredNormalize(t *testing.T) {
	c := cloudflaredChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`,
		`{"url":"http://x","ha_connections":17}`, `{"url":"http://x","min_connections":5}`, `{"url":"http://x","min_connections":-1}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	out, err := c.Normalize(json.RawMessage(`{"url":" http://127.0.0.1:2000/ready "}`))
	if err != nil || !strings.Contains(string(out), `"url":"http://127.0.0.1:2000"`) || !strings.Contains(string(out), `"min_connections":1`) || !strings.Contains(string(out), `"ha_connections":4`) {
		t.Fatalf("%s %v", out, err)
	}
	if got := c.Target(out); got != "127.0.0.1:2000" {
		t.Fatalf("target %q", got)
	}
}

func TestCloudflaredCheck(t *testing.T) {
	var body string
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/metrics":
			w.Write([]byte("# HELP build_info Build and version information\nbuild_info{goversion=\"go1.22.5\",revision=\"abc\",type=\"\",version=\"2024.8.2\"} 1\ncloudflared_tunnel_ha_connections 4\n"))
		case "/ready":
			w.WriteHeader(code)
			w.Write([]byte(body))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	ready := func(n int) string {
		b, _ := json.Marshal(map[string]any{"status": 200, "readyConnections": n, "connectorId": "1d2c3b4a-5e6f-7a8b-9c0d-1e2f3a4b5c6d"})
		return string(b)
	}
	cases := []struct {
		name, body      string
		code, min       int
		partialDown, up bool
		msg             string
	}{
		{"tam", ready(4), 200, 0, false, true, "cloudflared 2024.8.2: 4 tünel bağlantısı hazır (bağlayıcı 1d2c3b4a)"},
		{"eksik", ready(2), 200, 0, false, true, "tünel bağlantısı eksik, 2/4 hazır"},
		{"eksik down", ready(2), 200, 0, true, false, "eksik: 2/4 hazır"},
		{"en az alti", ready(1), 200, 2, false, false, "hazır tünel bağlantısı 1, en az 2 gerekli"},
		{"503 sifir", `{"status":503,"readyConnections":0,"connectorId":""}`, 503, 0, false, false, "hazır tünel bağlantısı 0, en az 1 gerekli"},
		{"degil", `{"x":1}`, 200, 0, false, false, "okunamadı"},
		{"404", "", 404, 0, false, false, "HTTP 404"},
		{"500", "", 500, 0, false, false, "HTTP 500"},
	}
	for _, tc := range cases {
		body, code = tc.body, tc.code
		cfg, err := cloudflaredChecker{}.Normalize(json.RawMessage(`{"url":"` + srv.URL + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		var c CloudflaredConfig
		json.Unmarshal(cfg, &c)
		if tc.min > 0 {
			c.MinConnections = tc.min
		}
		c.PartialDown = tc.partialDown
		raw, _ := json.Marshal(c)
		r := cloudflaredChecker{}.Check(context.Background(), raw)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
}
