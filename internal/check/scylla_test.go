package check

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestScyllaCheck(t *testing.T) {
	mode, downList, liveList := "NORMAL", `[]`, `["10.0.0.1","10.0.0.2","10.0.0.3"]`
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth = r.Header.Get("Authorization")
		switch r.URL.Path {
		case "/storage_service/operation_mode":
			fmt.Fprintf(w, "%q", mode)
		case "/gossiper/endpoint/down/":
			w.Write([]byte(downList))
		case "/gossiper/endpoint/live/":
			w.Write([]byte(liveList))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := scyllaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return scyllaChecker{}.Check(context.Background(), raw)
	}
	u := `"url":"` + srv.URL + `/"`
	if r := run(`{` + u + `}`); !r.Up || r.Message != "ScyllaDB sağlıklı: NORMAL, 3 canlı düğüm" {
		t.Fatalf("varsayılan: %+v", r)
	}
	if r := run(`{` + u + `,"min_live":4}`); r.Up || !strings.Contains(r.Message, "3 canlı düğüm (en az 4)") {
		t.Fatalf("min_live: %+v", r)
	}
	downList, liveList = `["10.0.0.3"]`, `["10.0.0.1","10.0.0.2"]`
	if r := run(`{` + u + `}`); r.Up || !strings.Contains(r.Message, "1 kapalı düğüm (sınır 0): 10.0.0.3") {
		t.Fatalf("kapalı: %+v", r)
	}
	if r := run(`{` + u + `,"max_down":1,"username":"u","password":"p"}`); !r.Up || !strings.Contains(r.Message, ", 1 kapalı düğüm") || !strings.HasPrefix(auth, "Basic ") {
		t.Fatalf("sınır içinde: %+v %q", r, auth)
	}
	mode = "DRAINED"
	if r := run(`{` + u + `,"max_down":1}`); r.Up || !strings.Contains(r.Message, "düğüm kipi DRAINED") {
		t.Fatalf("kip: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `/yok"}`); r.Up || !strings.Contains(r.Message, "REST API'si gibi görünmüyor (HTTP 404)") {
		t.Fatalf("404: %+v", r)
	}
	for _, bad := range []string{`{}`, `{"url":"ftp://x"}`, `{"url":"http://a/?q=1"}`, `{"url":"http://a","max_down":-1}`, `{"url":"http://a","min_live":20000}`} {
		if _, err := (scyllaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
