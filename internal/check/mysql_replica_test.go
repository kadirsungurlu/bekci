package check

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMySQLReplicaVerdict(t *testing.T) {
	n := func(v int64) *int64 { return &v }
	ok := mysqlReplica{IO: "Yes", SQL: "Yes", Lag: n(3)}
	cases := []struct {
		name string
		cfg  MySQLConfig
		rs   []mysqlReplica
		up   bool
		want string
	}{
		{"replika değil", MySQLConfig{ReplicaCheck: true}, nil, false, "replika değil"},
		{"sağlam", MySQLConfig{ReplicaCheck: true}, []mysqlReplica{ok}, true, "gecikmesi 3 sn"},
		{"sınır içinde", MySQLConfig{ReplicaCheck: true, ReplicaMaxLagSec: 3}, []mysqlReplica{ok}, true, "3 sn"},
		{"sınır aşıldı", MySQLConfig{ReplicaCheck: true, ReplicaMaxLagSec: 2}, []mysqlReplica{ok}, false, "sınır 2 sn"},
		{"io hata", MySQLConfig{ReplicaCheck: true}, []mysqlReplica{{IO: "Connecting", SQL: "Yes", IOError: "error connecting to source"}}, false, "IO iş parçacığı çalışmıyor (Connecting): error connecting"},
		{"sql durdu", MySQLConfig{ReplicaCheck: true}, []mysqlReplica{{IO: "Yes", SQL: "No"}}, false, "SQL iş parçacığı çalışmıyor (No)"},
		{"null gecikme sınırlı", MySQLConfig{ReplicaCheck: true, ReplicaMaxLagSec: 10}, []mysqlReplica{{IO: "Yes", SQL: "Yes"}}, false, "NULL"},
		{"null gecikme sınırsız", MySQLConfig{ReplicaCheck: true}, []mysqlReplica{{IO: "Yes", SQL: "Yes"}}, true, "replika çalışıyor"},
		{"çok kanal", MySQLConfig{ReplicaCheck: true}, []mysqlReplica{ok, {Channel: "b", IO: "Yes", SQL: "No"}}, false, "b: Replika SQL"},
	}
	for _, c := range cases {
		msg, up := mysqlReplicaVerdict(c.cfg, c.rs)
		if up != c.up || !strings.Contains(msg, c.want) {
			t.Errorf("%s: (%q, %v), beklenen %q %v", c.name, msg, up, c.want, c.up)
		}
	}
}

func TestMySQLReplicaNormalize(t *testing.T) {
	out, err := mysqlChecker{}.Normalize(json.RawMessage(`{"host":"db","replica_max_lag_sec":30}`))
	if err != nil {
		t.Fatal(err)
	}
	var c MySQLConfig
	json.Unmarshal(out, &c)
	if !c.ReplicaCheck || c.ReplicaMaxLagSec != 30 {
		t.Fatalf("gecikme sınırı replica_check açmalı: %+v", c)
	}
	if _, err := (mysqlChecker{}).Normalize(json.RawMessage(`{"host":"db","replica_max_lag_sec":90000}`)); err == nil {
		t.Fatal("sınır dışı kabul edildi")
	}
}
