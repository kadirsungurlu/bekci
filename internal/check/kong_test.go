package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKongNormalize(t *testing.T) {
	n, err := (kongChecker{}).Normalize(json.RawMessage(`{"url":"http://k.example.com:8001/","upstreams":" a , b,a,"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c KongConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://k.example.com:8001" || c.Upstreams != "a,b" {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","upstreams":"a/b"}`, `{"url":"http://x","max_unhealthy":-1}`,
		`{"url":"http://x","max_connections":-1}`, `{"url":"http://x","token":"a\nb"}`}
	for _, s := range bad {
		if _, err := (kongChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestKongCheck(t *testing.T) {
	status := func(reach string) string {
		return `{"database":{"reachable":` + reach + `},"server":{"connections_active":7,"total_requests":120,"connections_handled":9},"memory":{}}`
	}
	healthy := `{"data":[{"target":"10.0.0.1:80","health":"HEALTHY"},{"target":"10.0.0.2:80","health":"HEALTHCHECKS_OFF"}]}`
	sick := `{"data":[{"target":"10.0.0.1:80","health":"UNHEALTHY"},{"target":"10.0.0.2:80","health":"DNS_ERROR"},{"target":"10.0.0.3:80","health":"HEALTHY"}]}`
	cases := []struct {
		name, status string
		statusCode   int
		ready        string
		readyCode    int
		ups, upBody  string
		max, maxConn int
		token        string
		want         bool
		msg          string
	}{
		{"sağlıklı", status("true"), 200, `{"message":"ready"}`, 200, "", "", 0, 0, "", true, "7 etkin bağlantı, 120 istek"},
		{"veritabanı", status("false"), 200, "", 200, "", "", 0, 0, "", false, "database.reachable false"},
		{"hazır değil", status("true"), 200, `{"message":"no configuration available (empty configuration present)"}`, 503, "", "", 0, 0, "", false, "hazır değil (/status/ready): no configuration"},
		{"eski ready", status("true"), 200, "", 404, "", "", 0, 0, "", true, "120 istek"},
		{"bağlantı", status("true"), 200, "", 200, "", "", 0, 5, "", false, "7 etkin bağlantı (sınır 5)"},
		{"yetki", "", 401, "", 200, "", "", 0, 0, "", false, "yetki reddi (HTTP 401)"},
		{"belirteç", status("true"), 200, "", 200, "", "", 0, 0, "gizli", true, "120 istek"},
		{"başka", `<html>`, 200, "", 200, "", "", 0, 0, "", false, "ucu gibi görünmüyor"},
		{"upstream sağlıklı", status("true"), 200, "", 200, "web", healthy, 0, 0, "", true, "1 upstream, 2 hedef sağlıklı"},
		{"upstream sağlıksız", status("true"), 200, "", 200, "web", sick, 0, 0, "", false, "2/3 hedef sağlıksız (sınır 0): web/10.0.0.1:80 (unhealthy), web/10.0.0.2:80 (dns_error)"},
		{"sınır içinde", status("true"), 200, "", 200, "web", sick, 2, 0, "", true, "sınır içinde"},
		{"upstream yok", status("true"), 200, "", 200, "web,z", healthy, 0, 0, "", false, "upstream bulunamadı: z"},
		{"hedef yok", status("true"), 200, "", 200, "web", `{"data":[]}`, 0, 0, "", false, "hedefi yok: web"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if c.token != "" && r.Header.Get("Kong-Admin-Token") != c.token {
				w.WriteHeader(401)
				return
			}
			switch r.URL.Path {
			case "/status":
				w.WriteHeader(c.statusCode)
				w.Write([]byte(c.status))
			case "/status/ready":
				w.WriteHeader(c.readyCode)
				w.Write([]byte(c.ready))
			case "/upstreams":
				w.Write([]byte(`{"data":[]}`))
			case "/upstreams/web/health":
				w.Write([]byte(c.upBody))
			default:
				w.WriteHeader(404)
				w.Write([]byte(`{"message":"Not found"}`))
			}
		}))
		cfg, _ := json.Marshal(KongConfig{URL: srv.URL, Upstreams: c.ups, MaxUnhealthy: c.max, MaxConnections: c.maxConn, Token: c.token})
		raw, err := (kongChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (kongChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}

// Kong hedef listesini sayfalar; imi sayı ya da metin olabilir.
func TestKongPages(t *testing.T) {
	mode := "sayi"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		off := r.URL.Query().Get("offset")
		switch r.URL.Path {
		case "/status":
			w.Write([]byte(`{"database":{"reachable":true},"server":{"connections_active":1,"total_requests":2}}`))
		case "/upstreams":
			if mode == "durum" {
				w.WriteHeader(404)
				return
			}
			w.Write([]byte(`{"data":[]}`))
		case "/upstreams/web/health":
			switch {
			case mode == "durum":
				w.WriteHeader(404)
			case mode == "sonsuz":
				w.Write([]byte(`{"data":[{"target":"a:1","health":"HEALTHY"}],"offset":"` + off + `x"}`))
			case off == "" && mode == "sayi":
				w.Write([]byte(`{"data":[{"target":"a:1","health":"HEALTHY"}],"offset":100,"next":"/x"}`))
			case off == "":
				w.Write([]byte(`{"data":[{"target":"a:1","health":"HEALTHY"}],"offset":"a+b/=="}`))
			case off == "100" || off == "a+b/==":
				w.Write([]byte(`{"data":[{"target":"b:1","health":"UNHEALTHY"}],"offset":null}`))
			default:
				t.Errorf("offset %q", off)
			}
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	for _, c := range []struct{ mode, msg string }{
		{"sayi", "1/2 hedef sağlıksız (sınır 0): web/b:1"},
		{"metin", "1/2 hedef sağlıksız (sınır 0): web/b:1"},
		{"sonsuz", "sonuna kadar okunamadı (web)"},
		{"durum", "durum API'si (status_listen)"},
	} {
		mode = c.mode
		raw, _ := (kongChecker{}).Normalize(json.RawMessage(`{"url":"` + srv.URL + `","upstreams":"web"}`))
		r := (kongChecker{}).Check(context.Background(), raw)
		if r.Up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: %+v", c.mode, r)
		}
		assertEnglish(t, r.Message)
	}
}
