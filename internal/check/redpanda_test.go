package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestRedpandaCheck(t *testing.T) {
	body := `{"is_healthy":true,"unhealthy_reasons":[],"controller_id":0,"all_nodes":[0,1,2],"nodes_down":[],"nodes_in_recovery_mode":[],"leaderless_partitions":[],"leaderless_count":0,"under_replicated_partitions":[],"under_replicated_count":0}`
	status := http.StatusOK
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, p, ok := r.BasicAuth(); ok && (u != "admin" || p != "gizli") {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		if r.URL.Path != "/v1/cluster/health_overview" {
			http.NotFound(w, r)
			return
		}
		w.WriteHeader(status)
		w.Write([]byte(body))
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		raw, err := redpandaChecker{}.Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return redpandaChecker{}.Check(context.Background(), raw)
	}
	base := `{"url":"` + srv.URL + `"`
	if r := run(base + `}`); !r.Up || !strings.Contains(r.Message, "3 düğüm") {
		t.Fatalf("sağlıklı: %+v", r)
	}
	if r := run(base + `,"min_nodes":4}`); r.Up || !strings.Contains(r.Message, "küme düğümü 3 (en az 4)") {
		t.Fatalf("min_nodes: %+v", r)
	}
	body = `{"is_healthy":false,"unhealthy_reasons":["nodes_down","under_replicated_partitions","leaderless_partitions"],"controller_id":0,"all_nodes":[0,1,2],"nodes_down":[2],"nodes_in_recovery_mode":[],"leaderless_partitions":[{"ns":"kafka","topic":"a","partition_id":0}],"leaderless_count":1,"under_replicated_partitions":[{},{}],"under_replicated_count":2}`
	r := run(base + `}`)
	if r.Up || !strings.Contains(r.Message, "kapalı düğüm 1 (en çok 0): 2") || !strings.Contains(r.Message, "lidersiz bölüm 1") || !strings.Contains(r.Message, "eksik kopyalı bölüm 2") {
		t.Fatalf("kapalı düğüm: %+v", r)
	}
	if r := run(base + `,"max_down":1,"max_leaderless":1,"max_under_replicated":2}`); !r.Up {
		t.Fatalf("sınırlar içinde: %+v", r)
	}
	body = `{"is_healthy":false,"unhealthy_reasons":["no_elected_controller"],"controller_id":-1,"all_nodes":[0],"nodes_down":[],"nodes_in_recovery_mode":[0]}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "denetleyici") || !strings.Contains(r.Message, "kurtarma kipinde") {
		t.Fatalf("denetleyici: %+v", r)
	}
	if r := run(base + `,"username":"admin","password":"yanlis"}`); r.Up || !strings.Contains(r.Message, "HTTP 401") {
		t.Fatalf("401: %+v", r)
	}
	body = `{}`
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("boş: %+v", r)
	}
	status = http.StatusServiceUnavailable
	if r := run(base + `}`); r.Up || !strings.Contains(r.Message, "503") {
		t.Fatalf("503: %+v", r)
	}
	for _, bad := range []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x?a=1"}`, `{"url":"http://x","max_down":-1}`, `{"url":"http://x","min_nodes":5000}`} {
		if _, err := (redpandaChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("geçersiz kabul edildi: %s", bad)
		}
	}
}
