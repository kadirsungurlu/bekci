package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestNetbirdCheck(t *testing.T) {
	body := ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Token nbp_1" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/api/peers" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := netbirdChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return netbirdChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/api/","token":"nbp_1"`
	ok := `[{"name":"web-1","ip":"100.64.0.1","connected":true,"groups":[{"name":"All"}]},` +
		`{"name":"db-1","ip":"100.64.0.2","connected":true,"groups":[{"name":"All"},{"name":"db"}]}]`
	mixed := `[{"name":"web-1","connected":false,"groups":[{"name":"All"}]},` +
		`{"name":"","hostname":"laptop","connected":false,"groups":[{"name":"All"}]},` +
		`{"name":"db-1","connected":true,"groups":[{"name":"db"}]},` +
		`{"name":"db-2","connected":false,"groups":[{"name":"db"}]}]`
	cases := []struct {
		name, cfg, body string
		up              bool
		want            string
	}{
		{"hepsi bagli", base + `}`, ok, true, "NetBird çalışıyor: 2 eş bağlı"},
		{"cevrim disi", base + `}`, mixed, false, "NetBird: 3/4 eş çevrim dışı: web-1, laptop, db-2"},
		{"sinir icinde", base + `,"max_offline":3}`, mixed, true, "4 eş, 3 çevrim dışı"},
		{"onek", base + `,"peers":"DB-*"}`, mixed, false, "1/2 eş çevrim dışı: db-2"},
		{"tam ad", base + `,"peers":"db-1, laptop"}`, mixed, false, "1/2 eş çevrim dışı: laptop"},
		{"grup", base + `,"group":"db","max_offline":1}`, mixed, true, "2 eş, 1 çevrim dışı"},
		{"suzgec bos", base + `,"peers":"yok"}`, ok, false, "süzgece uyan eş yok"},
		{"bos liste", base + `}`, `[]`, false, "hiç eş döndürmedi"},
		{"bozuk", base + `}`, `{`, false, "okunamadı"},
		{"html", base + `}`, "\n<!DOCTYPE html>", false, "web sayfası döndü"},
		{"baska json", base + `}`, `[{"name":"x"}]`, false, "okunamadı"},
		{"belirtec yanlis", `{"url":"` + srv.URL + `","token":"zz"}`, ok, false, "HTTP 401"},
		{"kapali", `{"url":"http://127.0.0.1:1","token":"nbp_1"}`, ok, false, ""},
	}
	for _, tc := range cases {
		body = tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x","token":"k"}`, `{"url":"http://x"}`, `{"url":"http://x","token":"k","max_offline":-1}`, `{"url":"http://u:p@x","token":"k"}`, `{"url":"http://x","token":"a b"}`} {
		if _, err := (netbirdChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçersiz kabul edildi: %s", bad)
		}
	}
}

func TestNetbirdAdres(t *testing.T) {
	for in, want := range map[string]string{
		"https://nb.ornek.com/":                   "https://nb.ornek.com",
		"https://nb.ornek.com/api/peers":          "https://nb.ornek.com",
		"https://nb.ornek.com/peers?tab=servers":  "https://nb.ornek.com",
		"https://nb.ornek.com/peer?id=abc#x":      "https://nb.ornek.com",
		"https://ornek.com/nb/control-center":     "https://ornek.com/nb",
		"https://app.netbird.io/peers":            "https://api.netbird.io",
		"https://api.netbird.io":                  "https://api.netbird.io",
		"http://10.0.0.5:33073/settings?tab=auth": "http://10.0.0.5:33073",
	} {
		raw, err := netbirdChecker{}.Normalize(json.RawMessage(`{"url":"` + in + `","token":"k"}`))
		if err != nil {
			t.Fatalf("%s: %v", in, err)
		}
		var c NetbirdConfig
		json.Unmarshal(raw, &c)
		if c.URL != want {
			t.Errorf("%s -> %s, beklenen %s", in, c.URL, want)
		}
	}
	if up, msg := netbirdVerdict(NetbirdConfig{}, 400, []byte("Client sent an HTTP request to an HTTPS server.\n")); up || !strings.Contains(msg, "https://") {
		t.Errorf("tls: %v %q", up, msg)
	}
}
