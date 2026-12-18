package check

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestEtcdNormalize(t *testing.T) {
	n, err := (etcdChecker{}).Normalize(json.RawMessage(`{"url":"https://e.example.com:2379/","max_db_pct":80}`))
	if err != nil {
		t.Fatal(err)
	}
	var c EtcdConfig
	json.Unmarshal(n, &c)
	if c.URL != "https://e.example.com:2379" || c.MaxDBPct != 0 {
		t.Errorf("metrik kapalıyken sınırlar sıfırlanmalı: %+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"ftp://x"}`, `{"url":"http://x/health"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","metrics":true,"max_db_pct":101}`, `{"url":"http://x","max_leader_changes":-1}`,
		`{"url":"http://x","tls_cert":"x"}`, `{"url":"http://x","tls_ca":"yok"}`}
	for _, s := range bad {
		if _, err := (etcdChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

const etcdMetricsOK = `# HELP etcd_server_has_leader x
# TYPE etcd_server_has_leader gauge
etcd_server_has_leader 1
etcd_server_leader_changes_seen_total 3
etcd_mvcc_db_total_size_in_bytes 2.097152e+07
etcd_server_quota_backend_bytes 2.147483648e+09
`

func TestEtcdVerdict(t *testing.T) {
	ok := parseEtcdMetrics([]byte(etcdMetricsOK))
	c := EtcdConfig{Metrics: true, MaxLeaderChanges: 2, MaxDBPct: 50}
	if r := etcdVerdict(c, ok, 0, false, 1); !r.Up || !strings.Contains(r.Message, "%1.0 dolu") {
		t.Errorf("ilk: %+v", r)
	}
	if r := etcdVerdict(c, ok, 2, true, 1); !r.Up || !strings.Contains(r.Message, "1 lider değişimi") {
		t.Errorf("tek değişim: %+v", r)
	}
	if r := etcdVerdict(c, ok, 0, true, 1); r.Up || !strings.Contains(r.Message, "3 lider değişimi (sınır 2)") {
		t.Errorf("çok değişim: %+v", r)
	}
	if r := etcdVerdict(c, ok, 10, true, 1); !r.Up {
		t.Errorf("sayaç sıfırlanması (yeniden başlama) down saymamalı: %+v", r)
	}
	full := ok
	full.dbSize = 1.9e9
	if r := etcdVerdict(c, full, 0, false, 1); r.Up || !strings.Contains(r.Message, "sınır %50") {
		t.Errorf("kota: %+v", r)
	}
	nl := ok
	nl.hasLeader = 0
	if r := etcdVerdict(c, nl, 0, false, 1); r.Up || !strings.Contains(r.Message, "lider görmüyor") {
		t.Errorf("lider yok: %+v", r)
	}
	if r := etcdVerdict(c, parseEtcdMetrics([]byte("foo 1\n")), 0, false, 1); r.Up {
		t.Errorf("metrik yok: %+v", r)
	}
}

func TestEtcdCheck(t *testing.T) {
	cases := []struct {
		name, health string
		metrics      bool
		up           bool
		msg          string
	}{
		{"sağlıklı", `{"health":"true","reason":""}`, false, true, "etcd sağlıklı"},
		{"metrikli", `{"health":"true"}`, true, true, "lider var"},
		{"sağlıksız", `{"health":"false","reason":"RAFT NO LEADER"}`, false, false, "RAFT NO LEADER"},
		{"başka yanıt", `<html>`, false, false, "etcd /health"},
	}
	for _, c := range cases {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			switch r.URL.Path {
			case "/health":
				w.Write([]byte(c.health))
			case "/metrics":
				w.Write([]byte(etcdMetricsOK))
			default:
				w.WriteHeader(404)
			}
		}))
		cfg := `{"url":"` + srv.URL + `"}`
		if c.metrics {
			cfg = `{"url":"` + srv.URL + `","metrics":true,"max_db_pct":90}`
		}
		raw, err := (etcdChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		r := (etcdChecker{}).Check(context.Background(), raw)
		srv.Close()
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
}
