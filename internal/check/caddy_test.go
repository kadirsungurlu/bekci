package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestCaddyNormalize(t *testing.T) {
	n, err := (caddyChecker{}).Normalize(json.RawMessage(`{"url":"http://c.example.com:2019/","upstreams":" a:80 , b:80,a:80,","max_failing":1}`))
	if err != nil {
		t.Fatal(err)
	}
	var c CaddyConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://c.example.com:2019" || c.Upstreams != "a:80,b:80" || c.MaxFailing != 1 {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/config"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_failing":-1}`, `{"url":"http://x","upstreams":"a b"}`}
	for _, s := range bad {
		if _, err := (caddyChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestCaddyCheck(t *testing.T) {
	cases := []struct {
		name, body string
		code       int
		ups        string
		max        int
		want       bool
		msg        string
	}{
		{"sağlıklı", `[{"address":"a:80","num_requests":2,"fails":0},{"address":"b:80","num_requests":0,"fails":0}]`, 200, "", 0, true, "2 upstream, hatalı yok"},
		{"hatalı", `[{"address":"a:80","fails":3},{"address":"b:80","fails":0}]`, 200, "", 0, false, "1/2 upstream hatalı (sınır 0): a:80 (3)"},
		{"sınır içinde", `[{"address":"a:80","fails":3},{"address":"b:80","fails":0}]`, 200, "", 1, true, "sınır içinde"},
		{"süzgeç", `[{"address":"a:80","fails":3},{"address":"b:80","fails":0}]`, 200, "b:80", 0, true, "1 upstream, hatalı yok"},
		{"süzgeçte yok", `[{"address":"a:80","fails":0}]`, 200, "a:80,c:80", 0, false, "bulunamadı: c:80"},
		{"boş", `[]`, 200, "", 0, false, "upstream'i yok"},
		{"host", `{"error":"host not allowed"}`, 403, "", 0, false, "origins"},
		{"başka", `<html>`, 200, "", 0, false, "ucu gibi görünmüyor"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.URL.Path != "/reverse_proxy/upstreams" {
				w.WriteHeader(404)
				return
			}
			w.WriteHeader(c.code)
			w.Write([]byte(c.body))
		}))
		cfg, _ := json.Marshal(CaddyConfig{URL: srv.URL, Upstreams: c.ups, MaxFailing: c.max})
		raw, err := (caddyChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (caddyChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

// Gerçek Caddy 2.11.9: etkin denetimde düşen upstream /reverse_proxy/upstreams
// yanıtında fails 0, yalnız /metrics'te sağlıksız (SAĞLAM-15).
func TestCaddyEtkinDenetim(t *testing.T) {
	metrics := "# TYPE caddy_reverse_proxy_upstreams_healthy gauge\n" +
		"caddy_reverse_proxy_upstreams_healthy{upstream=\"a:80\"} 1\n" +
		"caddy_reverse_proxy_upstreams_healthy{upstream=\"b:80\"} 0\n"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/metrics" {
			w.Write([]byte(metrics))
			return
		}
		w.Write([]byte(`[{"address":"a:80","num_requests":0,"fails":0},{"address":"b:80","num_requests":0,"fails":0}]`))
	}))
	defer srv.Close()
	for _, d := range []struct {
		ups  string
		max  int
		want bool
		msg  string
	}{
		{"", 0, false, "1/2 upstream hatalı (sınır 0): b:80"},
		{"", 1, true, "sınır içinde: b:80"},
		{"a:80", 0, true, "1 upstream, hatalı yok"},
	} {
		raw, _ := json.Marshal(CaddyConfig{URL: srv.URL, Upstreams: d.ups, MaxFailing: d.max})
		if r := (caddyChecker{}).Check(context.Background(), raw); r.Up != d.want || !strings.Contains(r.Message, d.msg) {
			t.Errorf("%+v: %+v", d, r)
		}
	}
}
