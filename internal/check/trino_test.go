package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
)

func TestTrinoCheck(t *testing.T) {
	state, starting, coord := "ACTIVE", false, true
	var user, nextHost string
	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		user = r.Header.Get("X-Trino-User")
		switch {
		case r.URL.Path == trinoInfoPath:
			fmt.Fprintf(w, `{"nodeId":"c1","state":%q,"nodeVersion":{"version":"484"},"coordinator":%t,"starting":%t}`, state, coord, starting)
		case r.Method == http.MethodPost && r.URL.Path == trinoStatementPath:
			// nextUri başka bir ana makineyi gösterse de istek yapılandırılan adrese gitmeli
			fmt.Fprintf(w, `{"nextUri":"http://baska.invalid:1/v1/statement/queued/q1/x/1","stats":{"state":"QUEUED"}}`)
		case r.URL.Path == "/v1/statement/queued/q1/x/1":
			nextHost = r.Host
			fmt.Fprintf(w, `{"nextUri":"%s/v1/statement/executing/q1/y/2","data":[["c1",true,"active"],["w1",false,"active"]],"stats":{"state":"RUNNING"}}`, srv.URL)
		case r.URL.Path == "/v1/statement/executing/q1/y/2":
			w.Write([]byte(`{"data":[["w2",false,"shutting_down"]],"stats":{"state":"FINISHED"}}`))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := trinoChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return trinoChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "Trino koordinatörü etkin, sürüm 484" || user != "bekci" {
		t.Fatalf("varsayılan: %+v %q", r, user)
	}
	if r := run(`{` + u + `,"min_workers":1,"username":"izle"}`); !r.Up || r.Message != "Trino sağlıklı: 1 etkin işçi, etkin olmayan: w2 (shutting_down), sürüm 484" || user != "izle" {
		t.Fatalf("işçi: %+v", r)
	}
	if !strings.HasPrefix(srv.URL, "http://"+nextHost) {
		t.Fatalf("nextUri yeniden yazılmadı: %s", nextHost)
	}
	if r := run(`{` + u + `,"min_workers":2}`); r.Up || r.Message != "Trino sağlıksız: 1 etkin işçi (en az 2): w2 (shutting_down)" {
		t.Fatalf("eksik işçi: %+v", r)
	}
	starting = true
	if r := run(`{` + u + `,"min_workers":2}`); r.Up || r.Message != "Trino koordinatörü başlatılıyor" {
		t.Fatalf("starting: %+v", r)
	}
	starting, state = false, "SHUTTING_DOWN"
	if r := run(`{` + u + `}`); r.Up || r.Message != "Trino koordinatör durumu SHUTTING_DOWN" {
		t.Fatalf("state: %+v", r)
	}
	state, coord = "ACTIVE", false
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "işçisi") {
		t.Fatalf("işçi adresi: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","min_workers":-1}`} {
		if _, err := (trinoChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}

// BEKCI_TEST_TRINO=http://127.0.0.1:8080 gerçek Trino'ya karşı.
func TestTrinoReal(t *testing.T) {
	addr := os.Getenv("BEKCI_TEST_TRINO")
	if addr == "" {
		t.Skip("BEKCI_TEST_TRINO yok")
	}
	for _, cfg := range []string{`{"url":"` + addr + `"}`, `{"url":"` + addr + `","min_workers":1}`} {
		raw, _ := trinoChecker{}.Normalize(json.RawMessage(cfg))
		r := trinoChecker{}.Check(context.Background(), raw)
		t.Logf("%s -> up=%v %s (%d ms)", cfg, r.Up, r.Message, r.PingMs)
	}
}
