package check

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestRedisInfoVerdict(t *testing.T) {
	master := parseRedisInfo("# Replication\r\nrole:master\r\nconnected_slaves:2\r\n# Memory\r\nused_memory:800\r\nmaxmemory:1000\r\ntotal_system_memory:100000\r\n")
	replicaUp := parseRedisInfo("role:slave\r\nmaster_link_status:up\r\nused_memory:10\r\nmaxmemory:0\r\ntotal_system_memory:1000\r\n")
	replicaDown := parseRedisInfo("role:slave\r\nmaster_link_status:down\r\nmaster_link_down_since_seconds:42\r\n")
	cases := []struct {
		name string
		c    RedisConfig
		info map[string]string
		ok   bool
		msg  string
	}{
		{"master ok", RedisConfig{Role: "master"}, master, true, "master, 2 replika"},
		{"master expected replica", RedisConfig{Role: "replica"}, master, false, "Redis rolü master (beklenen: replica)"},
		{"replica up", RedisConfig{Role: "replica"}, replicaUp, true, "replika, ana bağlantı açık"},
		{"replica link down", RedisConfig{Role: "replica"}, replicaDown, false, "Ana sunucu bağlantısı kopuk (42 sn)"},
		{"no role", RedisConfig{Role: "master"}, map[string]string{}, false, "Redis rolü okunamadı (INFO replication)"},
		{"mem under", RedisConfig{MaxMemoryPct: 90}, master, true, "bellek %80"},
		{"mem over", RedisConfig{MaxMemoryPct: 75}, master, false, "Redis belleği %80 dolu (sınır %75)"},
		{"mem no maxmemory uses system", RedisConfig{MaxMemoryPct: 50}, replicaUp, true, "bellek %1"},
		{"both", RedisConfig{Role: "master", MaxMemoryPct: 90}, master, true, "master, 2 replika; bellek %80"},
		{"mem unreadable", RedisConfig{MaxMemoryPct: 50}, replicaDown, false, "Redis bellek kullanımı okunamadı (INFO memory)"},
	}
	for _, tc := range cases {
		msg, ok := redisInfoVerdict(tc.c, tc.info)
		if ok != tc.ok || msg != tc.msg {
			t.Errorf("%s: (%q,%v), beklenen (%q,%v)", tc.name, msg, ok, tc.msg, tc.ok)
		}
	}
}

func TestRedisNormalizeRole(t *testing.T) {
	c, _ := Get("redis")
	out, err := c.Normalize(json.RawMessage(`{"host":"r","role":"Slave","max_memory_pct":90}`))
	if err != nil || !strings.Contains(string(out), `"role":"replica"`) {
		t.Fatalf("%s %v", out, err)
	}
	for _, bad := range []string{`{"host":"r","role":"x"}`, `{"host":"r","max_memory_pct":101}`, `{"host":"r","max_memory_pct":-1}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s kabul edildi", bad)
		}
	}
}
