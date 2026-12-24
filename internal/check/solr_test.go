package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSolrNormalize(t *testing.T) {
	n, err := (solrChecker{}).Normalize(json.RawMessage(`{"url":"http://s.example.com:8983/","cores":" a , b,a,","password":"x"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c SolrConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://s.example.com:8983/solr" || c.Cores != "a,b" || c.Password != "" {
		t.Errorf("%+v", c)
	}
	n, _ = (solrChecker{}).Normalize(json.RawMessage(`{"url":"https://x/arama/solr/"}`))
	json.Unmarshal(n, &c)
	if c.URL != "https://x/arama/solr" {
		t.Errorf("%+v", c)
	}
	for _, a := range []string{"http://x:8983/solr/#/", "http://x:8983/solr/#/a/query?q=*:*", "http://x:8983/#"} {
		b, _ := json.Marshal(SolrConfig{URL: a})
		n, err := (solrChecker{}).Normalize(b)
		if err != nil {
			t.Fatalf("%s: %v", a, err)
		}
		json.Unmarshal(n, &c)
		if c.URL != "http://x:8983/solr" {
			t.Errorf("%s -> %s", a, c.URL)
		}
	}
	bad := []string{`{"url":""}`, `{"url":"#"}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","cores":"a/b"}`, `{"url":"http://x","username":"a:b"}`}
	for _, s := range bad {
		if _, err := (solrChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestSolrCheck(t *testing.T) {
	ok := `{"responseHeader":{"status":0},"initFailures":{},"status":{"a":{"name":"a"},"b":{"name":"b"}}}`
	cases := []struct {
		name, body string
		code       int
		cores      string
		ping       bool
		pingBad    string
		want       bool
		msg        string
	}{
		{"sağlıklı", ok, 200, "", false, "", true, "2 çekirdek yüklü, açılamayan yok"},
		{"initFailures", `{"initFailures":{"c":"org.apache.solr.common.SolrException: bozuk"},"status":{"a":{}}}`, 200, "", false, "", false, "açılamadı (initFailures): c"},
		{"süzgeç dışı hata", `{"initFailures":{"c":"x"},"status":{"a":{}}}`, 200, "a", false, "", true, "1 çekirdek"},
		{"süzgeçte yok", ok, 200, "a,z", false, "", false, "yüklü değil: z"},
		{"boş", `{"initFailures":{},"status":{}}`, 200, "", false, "", false, "yüklü çekirdek yok"},
		{"kimlik", `{}`, 401, "", false, "", false, "kimliği reddetti"},
		{"başka", `<html>`, 200, "", false, "", false, "ucu gibi görünmüyor"},
		{"ping ok", ok, 200, "", true, "", true, "ping OK"},
		{"ping kötü", ok, 200, "", true, "b", false, "1/2 çekirdek ping yanıtı vermedi: b"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch {
			case r.URL.Path == "/solr/admin/cores" && r.URL.Query().Get("action") == "STATUS":
				w.WriteHeader(c.code)
				w.Write([]byte(c.body))
			case strings.HasSuffix(r.URL.Path, "/admin/ping"):
				if r.URL.Path == "/solr/"+c.pingBad+"/admin/ping" {
					w.WriteHeader(503)
					w.Write([]byte(`{"error":{"msg":"Service disabled"}}`))
					return
				}
				w.Write([]byte(`{"responseHeader":{"status":0},"status":"OK"}`))
			default:
				w.WriteHeader(404)
			}
		}))
		cfg, _ := json.Marshal(SolrConfig{URL: srv.URL, Cores: c.cores, Ping: c.ping})
		raw, err := (solrChecker{}).Normalize(cfg)
		if err != nil {
			t.Fatal(err)
		}
		r := (solrChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.want || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}
