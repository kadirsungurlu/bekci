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

func TestPrefectCheck(t *testing.T) {
	pools := `[{"name":"default","type":"process","status":"READY","is_paused":false},{"name":"k8s","type":"kubernetes","status":"NOT_READY","is_paused":false},{"name":"eski","type":"process","status":"PAUSED","is_paused":true}]`
	late := "0"
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && (u != "admin" || p != "gizli") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		switch r.Method + " " + r.URL.Path {
		case "GET /api/health":
			w.Write([]byte("true"))
		case "POST /api/work_pools/filter":
			w.Write([]byte(pools))
		case "POST /api/flow_runs/count":
			b, _ := io.ReadAll(r.Body)
			if !strings.Contains(string(b), `"any_":["Late"]`) {
				w.WriteHeader(http.StatusBadRequest)
				return
			}
			w.Write([]byte(late))
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := prefectChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return prefectChecker{}.Check(context.Background(), raw)
	}
	u := srv.URL + "/api"
	if r := run(`{"url":"` + u + `/"}`); !r.Up || r.Message != "Prefect API sağlıklı" {
		t.Fatalf("sağlık: %+v", r)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); r.Up || !strings.Contains(r.Message, "/api ile bitmeli") {
		t.Fatalf("404 ipucu: %+v", r)
	}
	if r := run(`{"url":"` + u + `","auth_string":"admin:yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("kimlik: %+v", r)
	}
	if r := run(`{"url":"` + u + `","auth_string":"admin:gizli","check_pools":true}`); r.Up || !strings.Contains(r.Message, "1 iş havuzu hazır değil") || !strings.Contains(r.Message, "k8s") {
		t.Fatalf("havuz: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_pools":true,"max_not_ready":1}`); !r.Up || !strings.Contains(r.Message, "1/2 havuz hazır") {
		t.Fatalf("havuz sınırı: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_pools":true,"pools":"default"}`); !r.Up || !strings.Contains(r.Message, "1/1 havuz hazır") {
		t.Fatalf("havuz süzgeci: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_pools":true,"pools":"yok"}`); r.Up || !strings.Contains(r.Message, "bulunamadı: yok") {
		t.Fatalf("olmayan havuz: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_late":true}`); !r.Up || !strings.Contains(r.Message, "0 geciken akış") {
		t.Fatalf("late 0: %+v", r)
	}
	late = "3"
	if r := run(`{"url":"` + u + `","check_late":true,"max_late":2}`); r.Up || !strings.Contains(r.Message, "3 akış gecikmede") {
		t.Fatalf("late: %+v", r)
	}
	if r := run(`{"url":"` + u + `","check_late":true,"max_late":5}`); !r.Up {
		t.Fatalf("late sınır: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x/api"}`, `{"url":"http://x/api?a=1"}`, `{"url":"http://x/api","auth_string":"tek"}`, `{"url":"http://x/api","check_pools":true,"max_not_ready":-1}`} {
		if _, err := (prefectChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
