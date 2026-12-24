package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGraylogNormalize(t *testing.T) {
	c := graylogChecker{}
	for _, bad := range []string{`{}`, `{"url":"ftp://x","token":"a"}`, `{"url":"http://u:p@x","token":"a"}`, `{"url":"http://x?a=1","token":"a"}`, `{"url":"http://x"}`, `{"url":"http://x","username":"a:b"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeliydi: %s", bad)
		}
	}
	raw, err := c.Normalize(json.RawMessage(`{"url":" https://g.ornek.com/api/ ","token":"t","username":"x","password":"y"}`))
	if err != nil {
		t.Fatal(err)
	}
	var got GraylogConfig
	json.Unmarshal(raw, &got)
	if got.URL != "https://g.ornek.com" || got.Username != "" || got.Password != "" {
		t.Fatalf("normalize: %+v", got)
	}
	// tarayıcıdan kopyalanan pano adresi köke iner
	for in, want := range map[string]string{
		"https://g.ornek.com/search?q=x&rangetype=relative#a": "https://g.ornek.com",
		"https://g.ornek.com/system/overview":                 "https://g.ornek.com",
		"https://o.com/graylog/streams/abc/search":            "https://o.com/graylog",
	} {
		raw, err := c.Normalize(json.RawMessage(`{"url":"` + in + `","token":"t"}`))
		json.Unmarshal(raw, &got)
		if err != nil || got.URL != want {
			t.Errorf("%s -> %q %v", in, got.URL, err)
		}
	}
}

func TestGraylogCheck(t *testing.T) {
	lb, lbCode, healthCode := "ALIVE", 200, 200
	health, sys := `{"status":"green","shards":{"active":12,"initializing":0,"relocating":0,"unassigned":0}}`, `{"version":"6.1.4+abc","is_processing":true}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/g/api/system/lbstatus":
			// gerçek Graylog 7.0: düz metin uç Accept: application/json'a 406 verir
			if r.Header.Get("Accept") == "application/json" {
				w.WriteHeader(http.StatusNotAcceptable)
				return
			}
			w.WriteHeader(lbCode)
			w.Write([]byte(lb))
			return
		}
		u, p, ok := r.BasicAuth()
		if !ok || !((u == "tok" && p == "token") || (u == "admin" && p == "pw")) {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.URL.Path {
		case "/g/api/system/indexer/cluster/health":
			w.WriteHeader(healthCode)
			w.Write([]byte(health))
		case "/g/api/system":
			w.Write([]byte(sys))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := graylogChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return graylogChecker{}.Check(context.Background(), raw)
	}
	tok := `{"url":"` + srv.URL + `/g","token":"tok"`
	cases := []struct {
		name   string
		cfg    string
		setup  func()
		up     bool
		substr string
	}{
		{"green", tok + `}`, func() {}, true, "Graylog 6.1.4 çalışıyor, dizin kümesi green (12 parça)"},
		{"parola", `{"url":"` + srv.URL + `/g/","username":"admin","password":"pw"}`, func() {}, true, "green"},
		{"yanlış parola", `{"url":"` + srv.URL + `/g","username":"admin","password":"x"}`, func() {}, false, "HTTP 401"},
		{"yellow", tok + `}`, func() {
			health = `{"status":"yellow","shards":{"active":10,"initializing":0,"relocating":0,"unassigned":2}}`
		}, true, "dizin kümesi yellow (2 atanmamış parça)"},
		{"yellow_down", tok + `,"yellow_down":true}`, func() {}, false, "yellow: 2 atanmamış"},
		{"red", tok + `}`, func() {
			health = `{"status":"red","shards":{"active":4,"initializing":0,"relocating":0,"unassigned":8}}`
		}, false, "red: 8 atanmamış"},
		{"duraklatılmış + throttled", tok + `}`, func() {
			health = `{"status":"green","shards":{"active":1}}`
			sys = `{"version":"5.2.0","is_processing":false}`
			lb, lbCode = "THROTTLED", 429
		}, true, "THROTTLED; mesaj işleme duraklatılmış"},
		{"dead", tok + `}`, func() { lb, lbCode = "DEAD", 503 }, false, "DEAD"},
		{"opensearch kapalı", tok + `}`, func() {
			lb, lbCode, healthCode = "ALIVE", 200, 500
			health = `{"type":"ApiError","message":"Couldn't read Elasticsearch cluster health"}`
		}, false, "dizin kümesine (OpenSearch) ulaşamıyor (HTTP 500): Couldn't read"},
		{"graylog değil", tok + `}`, func() { lb, lbCode = "<html>", 200 }, false, "okunamadı"},
	}
	for _, tc := range cases {
		tc.setup()
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.substr) {
			t.Errorf("%s: up=%v ileti=%q", tc.name, r.Up, r.Message)
		}
	}
}
