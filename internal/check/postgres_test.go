package check

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"
)

func TestPostgresNormalize(t *testing.T) {
	c, _ := Get("postgres")
	bad := []string{
		`{}`,
		`{"host":"x","port":70000}`,
		`{"host":"x","sslmode":"yolo"}`,
		`{"host":"x","bilinmeyen":1}`,
	}
	for _, b := range bad {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: doğrulama hatası bekleniyordu", b)
		} else {
			var ve ValidationError
			if !errors.As(err, &ve) {
				t.Errorf("%s: ValidationError bekleniyordu, %v geldi", b, err)
			}
		}
	}
	norm, err := c.Normalize(json.RawMessage(`{"host":"db.local","username":"kadir","password":"gizli","database":"app"}`))
	if err != nil {
		t.Fatal(err)
	}
	var cfg PostgresConfig
	json.Unmarshal(norm, &cfg)
	if cfg.Port != 5432 || cfg.Query != "SELECT 1" || cfg.SSLMode != "prefer" {
		t.Errorf("varsayılanlar yanlış: %+v", cfg)
	}
	target := c.Target(norm)
	if strings.Contains(target, "gizli") {
		t.Errorf("şifre hedefe sızdı: %s", target)
	}
	if target != "kadir@db.local:5432/app" {
		t.Errorf("hedef yanlış: %s", target)
	}
}

func TestPostgresConnRefused(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()

	r := run(t, "postgres", map[string]any{"host": "127.0.0.1", "port": port, "sslmode": "disable"})
	if r.Up || r.Message != "Bağlantı reddedildi" {
		t.Errorf("bağlantı reddi bekleniyordu: %+v", r)
	}
}

// TestPostgresLive gerçek bir PostgreSQL sunucusuna karşı çalışır.
// UPTIME_IT_POSTGRES="user:pass@host:port" biçiminde beklenir.
func TestPostgresLive(t *testing.T) {
	dsn := os.Getenv("UPTIME_IT_POSTGRES")
	if dsn == "" {
		t.Skip("UPTIME_IT_POSTGRES ayarlı değil, canlı test atlanıyor")
	}
	user, pass, host, port := splitUserPassHostPort(t, dsn)
	c, _ := Get("postgres")
	norm, err := c.Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"username":"` + user + `","password":"` + pass + `","sslmode":"disable"}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	r := c.Check(ctx, norm)
	if !r.Up || !strings.Contains(r.Message, "Sorgu başarılı") {
		t.Errorf("canlı PostgreSQL kontrolü başarısız: %+v", r)
	}
}

func TestPostgresReplicationNormalize(t *testing.T) {
	c, _ := Get("postgres")
	for _, b := range []string{
		`{"host":"x","replica_max_lag_sec":-1}`,
		`{"host":"x","replica_max_lag_sec":90000}`,
		`{"host":"x","primary_min_replicas":101}`,
		`{"host":"x","replica_max_lag_sec":30,"primary_min_replicas":1}`,
	} {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: hata bekleniyordu", b)
		}
	}
	if _, err := c.Normalize(json.RawMessage(`{"host":"x","replica_max_lag_sec":30}`)); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresReplicationVerdict(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	rep := PostgresConfig{ReplicaMaxLagSec: 30}
	pri := PostgresConfig{PrimaryMinReplicas: 2}
	cases := []struct {
		c         PostgresConfig
		inRec     bool
		lag       *float64
		str, hid  int
		ok        bool
		msgSubstr string
	}{
		{rep, true, f(0), 0, 0, true, "replika gecikmesi 0 sn"},
		{rep, true, f(29.6), 0, 0, true, "30 sn"},
		{rep, true, f(31), 0, 0, false, "Replika gecikmesi 31 sn (sınır 30 sn)"},
		{rep, true, nil, 0, 0, false, "ölçülemedi"},
		{rep, false, nil, 2, 0, false, "Sunucu birincil"},
		{pri, false, nil, 2, 0, true, "akıştaki replika 2"},
		{pri, false, nil, 1, 0, false, "Akıştaki replika 1 (en az 2)"},
		{pri, false, nil, 0, 2, false, "pg_monitor"},
		{pri, true, f(0), 0, 0, false, "Sunucu replika"},
	}
	for i, k := range cases {
		msg, ok := pgReplicationVerdict(k.c, k.inRec, k.lag, k.str, k.hid)
		if ok != k.ok || !strings.Contains(msg, k.msgSubstr) {
			t.Errorf("%d: %v %q", i, ok, msg)
		}
	}
}

// Canlı: UPTIME_IT_POSTGRES ("user:pass@host:port", birincil sunucu) ile rol denetimi.
func TestPostgresReplicationLive(t *testing.T) {
	dsn := os.Getenv("UPTIME_IT_POSTGRES")
	if dsn == "" {
		t.Skip("UPTIME_IT_POSTGRES yok")
	}
	user, pass, host, port := splitUserPassHostPort(t, dsn)
	c, _ := Get("postgres")
	run := func(extra string) Result {
		norm, err := c.Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"username":"` + user + `","password":"` + pass + `","sslmode":"disable",` + extra + `}`))
		if err != nil {
			t.Fatal(err)
		}
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return c.Check(ctx, norm)
	}
	if r := run(`"replica_max_lag_sec":30`); r.Up || !strings.Contains(r.Message, "Sunucu birincil") {
		t.Errorf("birincilde replika kipi: %+v", r)
	}
	if r := run(`"primary_min_replicas":1`); r.Up || !strings.Contains(r.Message, "Akıştaki replika 0") {
		t.Errorf("replikasız birincil: %+v", r)
	}
}

func TestPostgresLoadNormalize(t *testing.T) {
	c, _ := Get("postgres")
	for _, b := range []string{
		`{"host":"x","max_conn_pct":-1}`,
		`{"host":"x","max_conn_pct":101}`,
		`{"host":"x","max_xact_sec":90000}`,
		`{"host":"x","max_xid_age_pct":-1}`,
		`{"host":"x","max_xid_age_pct":101}`,
	} {
		if _, err := c.Normalize(json.RawMessage(b)); err == nil {
			t.Errorf("%s: hata bekleniyordu", b)
		}
	}
	if _, err := c.Normalize(json.RawMessage(`{"host":"x","max_conn_pct":80,"max_xact_sec":600,"replica_max_lag_sec":30}`)); err != nil {
		t.Fatal(err)
	}
}

func TestPostgresLoadVerdict(t *testing.T) {
	f := func(v float64) *float64 { return &v }
	conn := PostgresConfig{MaxConnPct: 80}
	xact := PostgresConfig{MaxXactSec: 600}
	both := PostgresConfig{MaxConnPct: 80, MaxXactSec: 600}
	cases := []struct {
		c          PostgresConfig
		conns, max int
		x          *float64
		hid        int
		ok         bool
		msgSubstr  string
	}{
		{conn, 80, 100, nil, 0, true, "bağlantı 80/100 (%80)"},
		{conn, 81, 100, nil, 0, false, "Bağlantı 81/100 (%81, sınır %80)"},
		{conn, 5, 0, nil, 0, true, "%0"},
		{xact, 3, 100, nil, 0, true, "en uzun işlem 0 sn"},
		{xact, 3, 100, f(600.9), 0, true, "en uzun işlem 600 sn"},
		{xact, 3, 100, f(601), 0, false, "En uzun açık işlem 601 sn (sınır 600 sn)"},
		{xact, 3, 100, f(5), 2, true, "pg_monitor"},
		{both, 10, 100, f(5), 0, true, "bağlantı 10/100 (%10); en uzun işlem 5 sn"},
		{both, 90, 100, f(5), 0, false, "Bağlantı 90/100"},
	}
	for i, k := range cases {
		msg, ok := pgLoadVerdict(k.c, k.conns, k.max, k.x, k.hid)
		if ok != k.ok || !strings.Contains(msg, k.msgSubstr) {
			t.Errorf("%d: %v %q", i, ok, msg)
		}
	}
}

// Canlı: UPTIME_IT_POSTGRES ile bağlantı yüzdesi ve uzun işlem sorgusu.
func TestPostgresLoadLive(t *testing.T) {
	dsn := os.Getenv("UPTIME_IT_POSTGRES")
	if dsn == "" {
		t.Skip("UPTIME_IT_POSTGRES yok")
	}
	user, pass, host, port := splitUserPassHostPort(t, dsn)
	c, _ := Get("postgres")
	norm, err := c.Normalize(json.RawMessage(`{"host":"` + host + `","port":` + port + `,"username":"` + user + `","password":"` + pass + `","sslmode":"disable","max_conn_pct":100,"max_xact_sec":86400,"max_xid_age_pct":100}`))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if r := c.Check(ctx, norm); !r.Up || !strings.Contains(r.Message, "bağlantı ") || !strings.Contains(r.Message, "en uzun işlem") || !strings.Contains(r.Message, "XID yaşı %") {
		t.Errorf("canlı: %+v", r)
	}
}

func TestPostgresXIDAgeVerdict(t *testing.T) {
	c := PostgresConfig{MaxXIDAgePct: 50}
	cases := []struct {
		age int64
		ok  bool
		sub string
	}{
		{0, true, "XID yaşı %0.0 (app)"},
		{1 << 30, true, "%50.0"},
		{1<<30 + 1<<24, false, "XID yaşı %50.8 (app: 1090519040, sınır %50); VACUUM FREEZE"},
		{-5, true, "%0.0"},
	}
	for i, k := range cases {
		msg, ok := pgXIDAgeVerdict(c, "app", k.age)
		if ok != k.ok || !strings.Contains(msg, k.sub) {
			t.Errorf("%d: %v %q", i, ok, msg)
		}
	}
}
