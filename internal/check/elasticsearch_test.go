package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func sahteES(t *testing.T, health string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, p, ok := r.BasicAuth()
		auth := r.Header.Get("Authorization")
		if !(ok && u == "mon" && p == "gizli") && auth != "ApiKey QUJDOmRlZg==" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/_cluster/health" {
			http.NotFound(w, r)
			return
		}
		w.Write([]byte(health))
	}))
}

func esRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := elasticsearchChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	return elasticsearchChecker{}.Check(context.Background(), n)
}

func TestElasticsearch(t *testing.T) {
	green := sahteES(t, `{"cluster_name":"logs","status":"green","number_of_nodes":3,"unassigned_shards":0,"active_shards_percent_as_number":100}`)
	defer green.Close()
	yellow := sahteES(t, `{"cluster_name":"logs","status":"yellow","number_of_nodes":1,"unassigned_shards":5,"active_shards_percent_as_number":50}`)
	defer yellow.Close()
	red := sahteES(t, `{"cluster_name":"logs","status":"red","number_of_nodes":2,"unassigned_shards":9,"active_shards_percent_as_number":40.5}`)
	defer red.Close()
	notES := sahteES(t, `<html>hi</html>`)
	defer notES.Close()
	b := func(u string, ek map[string]any) map[string]any {
		m := map[string]any{"url": u + "/", "username": "mon", "password": "gizli"}
		for k, v := range ek {
			m[k] = v
		}
		return m
	}
	cases := []struct {
		ad   string
		cfg  map[string]any
		up   bool
		frag string
	}{
		{"yeşil", b(green.URL, nil), true, "Küme logs yeşil: 3 düğüm"},
		{"api anahtarı", map[string]any{"url": green.URL, "api_key": "QUJDOmRlZg=="}, true, "yeşil"},
		{"yanlış parola", map[string]any{"url": green.URL, "username": "mon", "password": "x"}, false, "Kimlik doğrulama"},
		{"sarı varsayılan", b(yellow.URL, nil), false, "sarı: 5 atanmamış"},
		{"sarı kabul", b(yellow.URL, map[string]any{"yellow_ok": true}), true, "sarı: 1 düğüm"},
		{"sarı kabul + sınır", b(yellow.URL, map[string]any{"yellow_ok": true, "max_unassigned": 3}), false, "5 atanmamış parça, sınır 3"},
		{"kırmızı", b(red.URL, map[string]any{"yellow_ok": true}), false, "kırmızı: 9 atanmamış parça, etkin parça %40.5"},
		{"düğüm az", b(green.URL, map[string]any{"min_nodes": 4}), false, "3 düğüm, en az 4"},
		{"es değil", b(notES.URL, nil), false, "gibi görünmüyor"},
	}
	for _, c := range cases {
		r := esRun(t, c.cfg)
		if r.Up != c.up || !strings.Contains(r.Message, c.frag) {
			t.Errorf("%s: up=%v %q", c.ad, r.Up, r.Message)
		}
		assertEnglish(t, r.Message)
	}
}

func TestElasticsearchNormalize(t *testing.T) {
	bad := []string{
		`{"url":""}`,
		`{"url":"ftp://x"}`,
		`{"url":"http://u:p@x:9200"}`,
		`{"url":"http://x:9200","username":"a","api_key":"k"}`,
		`{"url":"http://x:9200","max_unassigned":-1}`,
		`{"url":"http://x:9200","api_key":"a b"}`,
	}
	for _, s := range bad {
		if _, err := (elasticsearchChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("kabul edildi: %s", s)
		}
	}
	n, err := elasticsearchChecker{}.Normalize(json.RawMessage(`{"url":" https://es:9200/ ","password":"p"}`))
	if err != nil || !strings.Contains(string(n), `"url":"https://es:9200"`) || strings.Contains(string(n), `"password":"p"`) {
		t.Fatalf("%v %s", err, n)
	}
	if got := (elasticsearchChecker{}).Target(n); got != "es:9200" {
		t.Fatal(got)
	}
}
