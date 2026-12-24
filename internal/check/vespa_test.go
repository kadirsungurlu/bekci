package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestVespaCheck(t *testing.T) {
	ccode, cbody := 200, `{"status":{"code":"up"}}`
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if a := r.Header.Get("Authorization"); a != "" && a != "Bearer tk" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/state/v1/health" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		w.WriteHeader(ccode)
		w.Write([]byte(cbody))
	}))
	defer srv.Close()
	cfgSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"status":{"code":"initializing","message":"waiting for config"}}`))
	}))
	defer cfgSrv.Close()
	okCfg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Write([]byte(`{"time":1,"status":{"code":"up"},"metrics":{}}`))
	}))
	defer okCfg.Close()
	run := func(cfg string) Result {
		raw, err := vespaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return vespaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	cases := []struct {
		name, cfg, body string
		code            int
		up              bool
		want            string
	}{
		{"up", base + `}`, `{"status":{"code":"up"}}`, 200, true, "Vespa çalışıyor"},
		{"down mesajli", base + `}`, `{"status":{"code":"down","message":"No search nodes"}}`, 503, false, "Vespa durumu down: No search nodes"},
		{"initializing", base + `}`, `{"status":{"code":"initializing"}}`, 200, false, "durumu initializing"},
		{"bozuk", base + `}`, `<html>`, 200, false, "okunamadı"},
		{"500 govdesiz", base + `}`, ``, 500, false, "HTTP 500"},
		{"config up", base + `,"config_url":"` + okCfg.URL + `"}`, `{"status":{"code":"up"}}`, 200, true, "config sunucusu çalışıyor"},
		{"config init", base + `,"config_url":"` + cfgSrv.URL + `"}`, `{"status":{"code":"up"}}`, 200, false, "Vespa config sunucusu durumu initializing: waiting"},
		{"config kapali", base + `,"config_url":"http://127.0.0.1:1"}`, `{"status":{"code":"up"}}`, 200, false, "Vespa config sunucusu: "},
		{"belirtec yanlis", base + `,"token":"zz"}`, `{"status":{"code":"up"}}`, 200, false, "HTTP 401"},
		{"belirtec ok", base + `,"token":"tk"}`, `{"status":{"code":"up"}}`, 200, true, "çalışıyor"},
	}
	for _, tc := range cases {
		ccode, cbody = tc.code, tc.body
		r := run(tc.cfg)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.want) {
			t.Errorf("%s: up=%v msg=%q", tc.name, r.Up, r.Message)
		}
	}
	srv404 := httptest.NewServer(http.NotFoundHandler())
	defer srv404.Close()
	if r := run(`{"url":"` + srv404.URL + `"}`); r.Up || !strings.Contains(r.Message, "404") {
		t.Errorf("404: %+v", r)
	}
}

// SAĞLAM-42b: Vespa 8 gerçek serviste searchnode durunca sağlık ucu "up"
// kalıyor, boş arama 503 + errors[code 10] veriyor (yanıt örneği oradan).
func TestVespaSearchProbe(t *testing.T) {
	scode, sbody := 200, `{"root":{"id":"toplevel","fields":{"totalCount":0},"coverage":{"coverage":100,"documents":0,"full":true,"nodes":1}}}`
	tenants := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/state/v1/health":
			w.Write([]byte(`{"status":{"code":"up"}}`))
		case "/search/":
			if r.URL.Query().Get("hits") != "0" || !strings.Contains(r.URL.Query().Get("yql"), "where false") {
				t.Errorf("arama sorgusu: %s", r.URL.RawQuery)
			}
			w.WriteHeader(scode)
			w.Write([]byte(sbody))
		case "/application/v2/tenant/":
			if tenants {
				w.Write([]byte(`{"tenants":["default"]}`))
				return
			}
			http.NotFound(w, r)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(u string) Result {
		raw, err := vespaChecker{}.Normalize(json.RawMessage(`{"url":"` + u + `"}`))
		if err != nil {
			t.Fatal(err)
		}
		return vespaChecker{}.Check(context.Background(), raw)
	}
	if r := run(srv.URL); !r.Up {
		t.Errorf("sağlıklı: %+v", r)
	}
	scode, sbody = 503, `{"root":{"id":"toplevel","fields":{"totalCount":0},"coverage":{"coverage":100,"documents":0,"full":true,"nodes":0},"errors":[{"code":10,"summary":"Backend communication error","source":"music","message":"Connection failure on nodes with distribution-keys: 0"}]}}`
	if r := run(srv.URL + "/search/?yql=select+*+from+music+where+true#x"); r.Up || !strings.Contains(r.Message, "içerik kümesine ulaşılamıyor (music): Backend communication error: Connection failure") {
		t.Errorf("içerik düğümü kapalı: %+v", r)
	}
	scode, sbody = 400, `{"root":{"errors":[{"code":4,"summary":"Invalid query parameter","message":"x"}]}}`
	if r := run(srv.URL); !r.Up {
		t.Errorf("sorgu hatası kesinti sayılmamalı: %+v", r)
	}
	scode, sbody = 404, `<html>No binding</html>`
	if r := run(srv.URL + "/document/v1/music/music/docid/1"); !r.Up {
		t.Errorf("arama ucu yok: %+v", r)
	}
	tenants = true
	if r := run(srv.URL); r.Up || !strings.Contains(r.Message, "config sunucusu (19071)") {
		t.Errorf("config sunucusu adresi: %+v", r)
	}
}

func TestVespaNormalize(t *testing.T) {
	bad := []string{
		`{"url":""}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","config_url":"x:19071"}`,
		`{"url":"http://x","token":"a\nb"}`,
	}
	for _, b := range bad {
		if _, err := (vespaChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("geçmemeliydi: %s", b)
		}
	}
	raw, err := vespaChecker{}.Normalize(json.RawMessage(`{"url":" http://x:8080/ ","config_url":" http://x:19071/ "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c VespaConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:8080" || c.ConfigURL != "http://x:19071" {
		t.Errorf("normalize: %+v", c)
	}
	if got := (vespaChecker{}).Target(raw); got != "x:8080" {
		t.Errorf("target %q", got)
	}
}
