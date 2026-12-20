package check

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestKsqlDBCheck(t *testing.T) {
	hcode, hbody, qbody := 200, "", ""
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && (u != "ali" || p != "pw") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch {
		case r.Method == http.MethodGet && r.URL.Path == "/healthcheck":
			w.WriteHeader(hcode)
			w.Write([]byte(hbody))
		case r.Method == http.MethodPost && r.URL.Path == "/ksql":
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), "SHOW QUERIES") || !strings.Contains(r.Header.Get("Content-Type"), "ksql") {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(qbody))
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := ksqldbChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return ksqldbChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	ok := `{"isHealthy":true,"details":{"metastore":{"isHealthy":true},"kafka":{"isHealthy":true},"commandRunner":{"isHealthy":true}}}`
	sick := `{"isHealthy":false,"details":{"metastore":{"isHealthy":true},"kafka":{"isHealthy":false},"commandRunner":{"isHealthy":false}}}`
	qs := `[{"@type":"queries","statementText":"SHOW QUERIES;","queries":[{"id":"CSAS_A_1","state":"RUNNING"},{"id":"CTAS_B_3","state":"ERROR"},{"id":"CSAS_C_5","state":"UNRESPONSIVE"}],"warnings":[]}]`
	cases := []struct {
		name, cfg, hb, qb string
		hc                int
		up                bool
		want              string
	}{
		{"saglikli", base + `}`, ok, "", 200, true, "sağlıklı"},
		{"bilesen", base + `}`, sick, "", 503, false, "commandRunner, kafka"},
		{"503 govdesiz", base + `}`, "", "", 503, false, "sağlıksız bildirdi"},
		{"genel false", base + `}`, `{"isHealthy":false}`, "", 200, false, "sağlıksız bildirdi"},
		{"bozuk", base + `}`, "x", "", 200, false, "okunamadı"},
		{"sorgu hatali", base + `,"check_queries":true}`, ok, qs, 200, false, "hatalı sorgu 2 > 0"},
		{"sorgu sinir ici", base + `,"check_queries":true,"max_failed_queries":2}`, ok, qs, 200, true, "3 sorgu, 2 hatalı"},
		{"sorgu temiz", base + `,"check_queries":true}`, ok, `[{"@type":"queries","queries":[{"id":"Q","state":"RUNNING"}]}]`, 200, true, "1 sorgu çalışıyor"},
		{"sorgu okunamadi", base + `,"check_queries":true}`, ok, `[{"@type":"x"}]`, 200, false, "okunamadı"},
		{"kimlik ok", base + `,"username":"ali","password":"pw"}`, ok, "", 200, true, "sağlıklı"},
		{"kimlik yanlis", base + `,"username":"ali","password":"x"}`, ok, "", 200, false, "HTTP 401"},
	}
	for _, tc := range cases {
		hcode, hbody, qbody = tc.hc, tc.hb, tc.qb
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

func TestKsqlDBNormalize(t *testing.T) {
	bad := []string{
		`{"url":""}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x"}`,
		`{"url":"http://x?a=1"}`,
		`{"url":"http://x","check_queries":true,"max_failed_queries":-1}`,
		`{"url":"http://x","username":"a:b"}`,
	}
	for _, b := range bad {
		if _, err := (ksqldbChecker{}).Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("geçmeliydi değil: %s", b)
		}
	}
	raw, err := ksqldbChecker{}.Normalize(json.RawMessage(`{"url":" http://x:8088/ ","max_failed_queries":5,"password":"p"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c KsqlDBConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:8088" || c.MaxFailedQueries != 0 || c.Password != "" {
		t.Errorf("normalize: %+v", c)
	}
	if got := (ksqldbChecker{}).Target(raw); got != "x:8088" {
		t.Errorf("target %q", got)
	}
}
