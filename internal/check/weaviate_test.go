package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestWeaviateCheck(t *testing.T) {
	readyCode := 200
	nodes := `{"nodes":[{"name":"w0","status":"HEALTHY","version":"1.30.0"},{"name":"w1","status":"HEALTHY"},{"name":"w2","status":"INDEXING"}]}`
	var gotAuth, gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/v1/.well-known/ready":
			w.WriteHeader(readyCode)
		case "/v1/nodes":
			gotAuth, gotQuery = r.Header.Get("Authorization"), r.URL.RawQuery
			w.Write([]byte(nodes))
		default:
			w.WriteHeader(404)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := weaviateChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return weaviateChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `/"`
	if r := run(base + `,"min_nodes":3,"api_key":"gizli"}`); !r.Up || !strings.Contains(r.Message, "3 düğüm sağlıklı") || gotAuth != "Bearer gizli" || gotQuery != "" {
		t.Fatalf("sağlıklı: %+v %q %q", r, gotAuth, gotQuery)
	}
	if r := run(base + `,"min_nodes":4}`); r.Up || !strings.Contains(r.Message, "düğüm sayısı 3, en az 4") {
		t.Fatalf("az düğüm: %+v", r)
	}
	nodes = `{"nodes":[{"name":"w0","status":"HEALTHY"},{"name":"w1","status":"UNAVAILABLE"}]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "w1 UNAVAILABLE") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(base + `,"max_unhealthy":1}`); !r.Up || !strings.Contains(r.Message, "sağlıksız 1") {
		t.Fatalf("sınır içi: %+v", r)
	}
	nodes = `{"nodes":[{"name":"w0","status":"HEALTHY","shards":[{"name":"s1","class":"Belge","vectorIndexingStatus":"READONLY"},{"name":"s2","class":"Belge","vectorIndexingStatus":"READY"}]}]}`
	if r := run(base + `}`); !r.Up {
		t.Fatalf("parça denetimi kapalı: %+v", r)
	}
	if r := run(base + `,"check_shards":true}`); r.Up || !strings.Contains(r.Message, "Belge/s1@w0") || gotQuery != "output=verbose" {
		t.Fatalf("readonly: %+v %q", r, gotQuery)
	}
	nodes = `{"nodes":[]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "boş") {
		t.Fatalf("boş: %+v", r)
	}
	nodes = "<html>"
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("bozuk: %+v", r)
	}
	readyCode = 503
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "hazır değil") {
		t.Fatalf("503: %+v", r)
	}
	readyCode = 401
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "reddetti") {
		t.Fatalf("401: %+v", r)
	}
	readyCode = 404
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "8080") {
		t.Fatalf("404: %+v", r)
	}
}

func TestWeaviateNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://u:p@x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_nodes":-1}`, `{"url":"http://x","max_unhealthy":-1}`} {
		if _, err := (weaviateChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	raw, err := weaviateChecker{}.Normalize(json.RawMessage(`{"url":" http://x:8080/ "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c WeaviateConfig
	json.Unmarshal(raw, &c)
	if c.URL != "http://x:8080" {
		t.Fatalf("%+v", c)
	}
}
