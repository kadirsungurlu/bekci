package check

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"
)

func TestPgpoolNormalize(t *testing.T) {
	ch := pgpoolChecker{}
	out, err := ch.Normalize(json.RawMessage(`{"host":" db ","username":"mon"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c PgpoolConfig
	json.Unmarshal(out, &c)
	if c.Port != 9999 || c.Database != "postgres" || c.SSLMode != "prefer" || c.Host != "db" {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{"host":"db"}`, `{"username":"u"}`, `{"host":"db","username":"u","max_down":-1}`, `{"host":"db","username":"u","sslmode":"x"}`} {
		if _, err := ch.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeliydi: %s", bad)
		}
	}
}

func TestPgpoolVerdict(t *testing.T) {
	p := pgpoolNode{ID: "0", Host: "pg0", Port: "5432", Status: "up", PgStatus: "up", Role: "primary", Delay: "0"}
	s1 := pgpoolNode{ID: "1", Host: "pg1", Port: "5432", Status: "up", PgStatus: "up", Role: "standby", Delay: "0"}
	s2 := pgpoolNode{ID: "2", Host: "pg2", Port: "5432", Status: "down", PgStatus: "down", Role: "standby", Delay: "0"}
	lag := s1
	lag.Delay = "52428800"
	pgdown := s1
	pgdown.PgStatus = "down"
	unused := pgpoolNode{ID: "3", Status: "unused", Role: "standby"}
	sp := p
	sp.Status = "down"
	main := p
	main.Role = "main"
	cases := []struct {
		c    PgpoolConfig
		n    []pgpoolNode
		up   bool
		want string
	}{
		{PgpoolConfig{}, []pgpoolNode{p, s1, unused}, true, "2/2 düğüm"},
		{PgpoolConfig{}, []pgpoolNode{p, s1, s2}, false, "çalışmayan düğüm sayısı 1 (sınır 0): #2 pg2:5432 down"},
		{PgpoolConfig{MaxDown: 1}, []pgpoolNode{p, s1, s2}, true, "#2 pg2:5432 down"},
		{PgpoolConfig{MaxDown: 5}, []pgpoolNode{sp, s1}, false, "birincil düğüm yok (#0 pg0:5432 down)"},
		{PgpoolConfig{}, []pgpoolNode{main, s1}, true, "birincil var"},
		{PgpoolConfig{MaxDelayMB: 10}, []pgpoolNode{p, lag}, false, "gecikmesi 50.0 MB (sınır 10 MB): #1"},
		{PgpoolConfig{MaxDelayMB: 100}, []pgpoolNode{p, lag}, true, ""},
		{PgpoolConfig{}, []pgpoolNode{p, pgdown}, true, ""},
		{PgpoolConfig{CheckPgDown: true}, []pgpoolNode{p, pgdown}, false, "pg_status down"},
		{PgpoolConfig{}, []pgpoolNode{unused}, false, "düğümü yok"},
	}
	for i, k := range cases {
		msg, ok := pgpoolVerdict(k.c, k.n)
		if ok != k.up || !strings.Contains(msg, k.want) {
			t.Errorf("%d: %v %q", i, ok, msg)
		}
	}
}

// BEKCI_TEST_PGPOOL=host:port,kullanıcı,parola
func TestPgpoolLive(t *testing.T) {
	v := os.Getenv("BEKCI_TEST_PGPOOL")
	if v == "" {
		t.Skip("BEKCI_TEST_PGPOOL yok")
	}
	p := strings.SplitN(v, ",", 3)
	hp := strings.SplitN(p[0], ":", 2)
	cfg, _ := json.Marshal(map[string]any{"host": hp[0], "port": atoiOr(hp[1]), "username": p[1], "password": p[2], "sslmode": "disable", "max_delay_mb": 1})
	raw, err := pgpoolChecker{}.Normalize(cfg)
	if err != nil {
		t.Fatal(err)
	}
	r := pgpoolChecker{}.Check(context.Background(), raw)
	t.Logf("%+v", r)
	if want := os.Getenv("BEKCI_TEST_PGPOOL_UP"); want != "0" && !r.Up {
		t.Fatal(r.Message)
	}
}
