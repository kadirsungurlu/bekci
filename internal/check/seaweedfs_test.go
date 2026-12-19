package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestSeaweedCheck(t *testing.T) {
	cluster := `{"IsLeader":true,"Leader":"10.0.0.1:9333.19333"}`
	dir := `{"Topology":{"Max":6,"Free":2,"DataCenters":[{"Racks":[{"DataNodes":[{"Url":"a:8080"},{"Url":"b:8080"}]}]}]}}`
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/cluster/status":
			w.Write([]byte(cluster))
		case "/dir/status":
			w.Write([]byte(dir))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := seaweedChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return seaweedChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "SeaweedFS sağlıklı: lider 10.0.0.1:9333, 2 birim sunucusu, 2/6 boş birim yuvası" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"min_free":3,"min_nodes":3}`); r.Up || !strings.Contains(r.Message, "2 birim sunucusu (en az 3), 2 boş birim yuvası (en az 3, toplam 6)") {
		t.Fatalf("sınırlar: %+v", r)
	}
	cluster = `{"IsLeader":false,"Leader":"10.0.0.2:9333"}`
	if r := run(`{` + u + `,"min_free":2,"username":"u","password":"p"}`); !r.Up || !strings.Contains(r.Message, "lider 10.0.0.2:9333") || !strings.Contains(r.Message, "izleyici") || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("izleyici: %+v %q", r, auth)
	}
	cluster, dir = `{"IsLeader":false,"Leader":""}`, `{"Topology":{"Max":0,"Free":0,"DataCenters":[]}}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "lider seçilmemiş, bağlı birim sunucusu yok") {
		t.Fatalf("lider yok: %+v", r)
	}
	dir = `{"Version":"x"}`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "master gibi görünmüyor (HTTP 200)") {
		t.Fatalf("topoloji yok: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "(HTTP 404)") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://a/?q=1"}`, `{"url":"http://a","min_free":-1}`, `{"url":"http://a","min_nodes":20000}`} {
		if _, err := (seaweedChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
	if seaweedLeader("h:1.2") != "h:1" || seaweedLeader("10.0.0.1:9333") != "10.0.0.1:9333" || seaweedLeader("a.b:9333") != "a.b:9333" {
		t.Fatal("seaweedLeader")
	}
}
