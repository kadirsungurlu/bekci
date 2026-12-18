package check

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPgBouncerNormalize(t *testing.T) {
	ch := pgbouncerChecker{}
	out, err := ch.Normalize(json.RawMessage(`{"host":" db ","username":"stats","pools":" app , ,web "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PgBouncerConfig
	json.Unmarshal(out, &c)
	if c.Host != "db" || c.Port != 6432 || c.SSLMode != "prefer" || c.Pools != "app,web" {
		t.Fatalf("normalize: %+v", c)
	}
	for _, bad := range []string{
		`{"username":"u"}`,
		`{"host":"h"}`,
		`{"host":"h","username":"u","port":70000}`,
		`{"host":"h","username":"u","sslmode":"x"}`,
		`{"host":"h","username":"u","max_waiting":-1}`,
		`{"host":"h","username":"u","max_wait_sec":90000}`,
	} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("hata bekleniyordu: %s", bad)
		}
	}
	if got := ch.Target(out); got != "stats@db:6432/pgbouncer" && !strings.Contains(got, "db:6432") {
		t.Errorf("target: %s", got)
	}
}

func TestPgBouncerVerdict(t *testing.T) {
	pools := []pgbPool{
		{Database: "pgbouncer", User: "pgbouncer", Waiting: 9, MaxWait: 99},
		{Database: "app", User: "app", Waiting: 3, MaxWait: 2.5},
		{Database: "web", User: "web", Waiting: 1, MaxWait: 12.04},
	}
	cases := []struct {
		c    PgBouncerConfig
		up   bool
		frag string
	}{
		{PgBouncerConfig{}, true, "2 havuz, 4 bekleyen istemci, en uzun bekleme 12.0 sn"},
		{PgBouncerConfig{MaxWaiting: 3}, false, "4 bekleyen istemci (sınır 3)"},
		{PgBouncerConfig{MaxWaiting: 4}, true, "4 bekleyen"},
		{PgBouncerConfig{MaxWaitSec: 10}, false, "12.0 sn (sınır 10 sn): web/web"},
		{PgBouncerConfig{Pools: "app", MaxWaitSec: 10}, true, "1 havuz, 3 bekleyen"},
		{PgBouncerConfig{Pools: "app,yok"}, false, "bulunamadı: yok"},
		{PgBouncerConfig{Pools: "pgbouncer", MaxWaiting: 5}, false, "9 bekleyen"},
	}
	for i, k := range cases {
		r := pgbouncerVerdict(k.c, pools, 3)
		if r.Up != k.up || !strings.Contains(r.Message, k.frag) {
			t.Errorf("%d: up=%v %q", i, r.Up, r.Message)
		}
	}
	if r := pgbouncerVerdict(PgBouncerConfig{}, nil, 1); !r.Up || !strings.Contains(r.Message, "0 havuz") {
		t.Errorf("boş: %+v", r)
	}
}

// BEKCI_TEST_PGBOUNCER=host:port,kullanıcı,parola ile gerçek PgBouncer'a karşı.
func TestPgBouncerLive(t *testing.T) {
	v := os.Getenv("BEKCI_TEST_PGBOUNCER")
	if v == "" {
		t.Skip("BEKCI_TEST_PGBOUNCER yok")
	}
	p := strings.SplitN(v, ",", 3)
	hp := strings.SplitN(p[0], ":", 2)
	cfg, _ := json.Marshal(map[string]any{"host": hp[0], "port": atoiOr(hp[1]), "username": p[1], "password": p[2], "sslmode": "disable"})
	raw, err := pgbouncerChecker{}.Normalize(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r := pgbouncerChecker{}.Check(context.Background(), raw)
	t.Logf("%+v", r)
	if !r.Up {
		t.Fatal(r.Message)
	}
}

func atoiOr(s string) int {
	n := 0
	for _, ch := range s {
		n = n*10 + int(ch-'0')
	}
	return n
}
