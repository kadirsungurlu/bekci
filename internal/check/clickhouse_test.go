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

func TestClickHouseNormalize(t *testing.T) {
	n, err := (clickhouseChecker{}).Normalize(json.RawMessage(`{"url":" http://ch.example.com:8123/ ","max_replica_delay_sec":60}`))
	if err != nil {
		t.Fatal(err)
	}
	var c ClickHouseConfig
	json.Unmarshal(n, &c)
	if c.URL != "http://ch.example.com:8123" || c.MaxDelaySec != 60 || !c.ReplicaCheck {
		t.Errorf("%+v", c)
	}
	bad := []string{`{"url":""}`, `{"url":"tcp://x:9000"}`, `{"url":"http://x/ping"}`, `{"url":"http://u:p@x"}`,
		`{"url":"http://x","max_replica_delay_sec":-1}`, `{"url":"http://x","max_replica_delay_sec":86401}`}
	for _, s := range bad {
		if _, err := (clickhouseChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("%s: hata bekleniyordu", s)
		}
	}
}

func TestClickHouseVerdict(t *testing.T) {
	ok := chReplicas{Version: "25.3", Count: 4, MaxDelay: 12, MaxTable: "db.t1"}
	cases := []struct {
		name string
		c    ClickHouseConfig
		r    chReplicas
		up   bool
		msg  string
	}{
		{"temiz", ClickHouseConfig{ReplicaCheck: true}, ok, true, "4 replika"},
		{"gecikme aşıldı", ClickHouseConfig{MaxDelaySec: 10}, ok, false, "12 sn (db.t1, sınır 10 sn)"},
		{"gecikme içinde", ClickHouseConfig{MaxDelaySec: 12}, ok, true, "sağlıklı"},
		{"salt okunur", ClickHouseConfig{ReplicaCheck: true}, chReplicas{Version: "25.3", Count: 2, Bad: 1, BadTable: "db.t2"}, false, "1 replika salt okunur"},
		{"replika yok", ClickHouseConfig{ReplicaCheck: true}, chReplicas{Version: "25.3"}, false, "replikalı tablo yok"},
	}
	for _, c := range cases {
		r := chVerdict(c.c, c.r, 1)
		if r.Up != c.up || !strings.Contains(r.Message, c.msg) {
			t.Errorf("%s: up=%v %q", c.name, r.Up, r.Message)
		}
	}
	if _, ok := parseCHReplicas([]byte("25.3.1\t3\t0\t\t7\tdb.t\n")); !ok {
		t.Error("geçerli TSV okunamadı")
	}
	if _, ok := parseCHReplicas([]byte("garip")); ok {
		t.Error("geçersiz TSV kabul edildi")
	}
}

func TestClickHouseCheck(t *testing.T) {
	var gotUser, gotKey, gotSQL string
	resp := "25.3.1\t3\t0\t\t7\tdb.t\n"
	code := 200
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/ping" {
			io.WriteString(w, "Ok.\n")
			return
		}
		gotUser, gotKey = r.Header.Get("X-ClickHouse-User"), r.Header.Get("X-ClickHouse-Key")
		b, _ := io.ReadAll(r.Body)
		gotSQL = string(b)
		w.WriteHeader(code)
		io.WriteString(w, resp)
	}))
	defer srv.Close()
	run := func(cfg string) Result {
		n, err := (clickhouseChecker{}).Normalize(json.RawMessage(cfg))
		if err != nil {
			t.Fatal(err)
		}
		return (clickhouseChecker{}).Check(context.Background(), n)
	}
	if r := run(`{"url":"` + srv.URL + `"}`); !r.Up || r.Message != "ClickHouse yanıt veriyor" || gotSQL != "" {
		t.Errorf("yalnız ping: %+v sql=%q", r, gotSQL)
	}
	if r := run(`{"url":"` + srv.URL + `","username":"mon","password":"gizli","replica_check":true}`); !r.Up || !strings.Contains(r.Message, "3 replika") {
		t.Errorf("replika: %+v", r)
	}
	if gotUser != "mon" || gotKey != "gizli" || !strings.Contains(gotSQL, "system.replicas") {
		t.Errorf("başlıklar/sorgu: %q %q %q", gotUser, gotKey, gotSQL)
	}
	code, resp = 516, "Code: 516. DB::Exception: mon: Authentication failed"
	if r := run(`{"url":"` + srv.URL + `","replica_check":true}`); r.Up || !strings.Contains(r.Message, "kimlik doğrulaması") {
		t.Errorf("kimlik: %+v", r)
	}
	code, resp = 500, "Code: 497. DB::Exception: mon: Not enough privileges"
	if r := run(`{"url":"` + srv.URL + `","replica_check":true}`); r.Up || !strings.Contains(r.Message, "GRANT SELECT") {
		t.Errorf("izin: %+v", r)
	}
}
