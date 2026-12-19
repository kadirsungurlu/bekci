package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestAPISIXCheck(t *testing.T) {
	body := `[{"name":"/apisix/upstreams/1","type":"http","nodes":[{"ip":"10.0.0.1","port":80,"status":"healthy"},{"ip":"10.0.0.2","port":80,"status":"mostly_healthy"}]},
{"name":"/apisix/routes/7","type":"http","nodes":[{"ip":"10.0.0.3","port":8080,"status":"unhealthy"}]}]`
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/healthcheck" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(code)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := apisixChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return apisixChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "sağlıksız düğüm 1 (en çok 0)") || !strings.Contains(r.Message, "/apisix/routes/7 10.0.0.3:8080") {
		t.Fatalf("sağlıksız: %+v", r)
	}
	if r := run(`{"url":"` + u + `","max_unhealthy":1}`); !r.Up || !strings.Contains(r.Message, "upstream 2, düğüm 3, sağlıksız 1") {
		t.Fatalf("sınır: %+v", r)
	}
	if r := run(`{"url":"` + u + `","upstreams":"1"}`); !r.Up || !strings.Contains(r.Message, "upstream 1, düğüm 2") {
		t.Fatalf("süzgeç: %+v", r)
	}
	if r := run(`{"url":"` + u + `","upstreams":"/apisix/upstreams/1, 9"}`); r.Up || !strings.Contains(r.Message, "9: sağlık denetimi kaydı yok") {
		t.Fatalf("olmayan: %+v", r)
	}
	// 2.x biçimi: status yok, healthy_nodes
	body = `[{"name":"/apisix/upstreams/1","nodes":[{"host":"a","port":80},{"host":"b","port":80}],"healthy_nodes":[{"host":"a","port":80}]}]`
	if r := run(`{"url":"` + u + `"}`); r.Up || !strings.Contains(r.Message, "/apisix/upstreams/1 b:80") {
		t.Fatalf("2.x: %+v", r)
	}
	body = `{}`
	if r := run(`{"url":"` + u + `"}`); !r.Up || !strings.Contains(r.Message, "etkin sağlık denetimi olan upstream yok") {
		t.Fatalf("boş: %+v", r)
	}
	if r := run(`{"url":"` + u + `/x"}`); r.Up || !strings.Contains(r.Message, "HTTP 404") {
		t.Fatalf("404: %+v", r)
	}
	if _, err := (apisixChecker{}).Normalize(json.RawMessage(`{"url":"ftp://x"}`)); err == nil {
		t.Fatal("şema kabul edildi")
	}
}

// Gerçek APISIX control API'sine karşı (BEKCI_TEST_APISIX=http://127.0.0.1:9092).
func TestAPISIXReal(t *testing.T) {
	u := os.Getenv("BEKCI_TEST_APISIX")
	if u == "" {
		t.Skip("BEKCI_TEST_APISIX yok")
	}
	for _, cfg := range []string{`{"url":"` + u + `"}`, `{"url":"` + u + `","upstreams":"/apisix/upstreams/1","max_unhealthy":1}`} {
		raw, err := apisixChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		t.Logf("%s -> %+v", cfg, apisixChecker{}.Check(context.Background(), raw))
	}
}
