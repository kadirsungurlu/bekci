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

func TestRedisLenVerdict(t *testing.T) {
	c := RedisConfig{Key: "q", MaxLen: 100}
	cases := []struct {
		typ  string
		n    int64
		ok   bool
		want string
	}{
		{"none", 0, true, "Anahtar yok, uzunluk 0: q"},
		{"list", 100, true, "q uzunluğu 100 (sınır 100)"},
		{"stream", 101, false, "q uzunluğu 101 (sınır 100)"},
		{"string", 0, false, "Anahtar türü string, uzunluk ölçülemez (list, stream, zset, set, hash): q"},
	}
	for _, tc := range cases {
		msg, ok := redisLenVerdict(c, tc.typ, tc.n)
		if ok != tc.ok || msg != tc.want {
			t.Errorf("%s/%d: %q %v", tc.typ, tc.n, msg, ok)
		}
	}
	for typ, cmd := range map[string]string{"list": "LLEN", "stream": "XLEN", "zset": "ZCARD", "set": "SCARD", "hash": "HLEN", "string": "", "none": ""} {
		if got := redisLenCmd(typ); got != cmd {
			t.Errorf("%s: %q", typ, got)
		}
	}
}

func TestRedisNormalizeMaxLen(t *testing.T) {
	var c redisChecker
	out, err := c.Normalize(json.RawMessage(`{"host":"r","key":" q ","expected":"x","max_len":5}`))
	if err != nil || !strings.Contains(string(out), `"max_len":5`) || !strings.Contains(string(out), `"expected":""`) || !strings.Contains(string(out), `"key":"q"`) {
		t.Fatalf("%s %v", out, err)
	}
	for _, bad := range []string{`{"host":"r","max_len":5}`, `{"host":"r","key":"q","max_len":-1}`, `{"host":"r","key":"q","max_len":1000000001}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("geçmeliydi: %s", bad)
		}
	}
}

func TestRedisClusterVerdict(t *testing.T) {
	cases := []struct {
		txt string
		ok  bool
		msg string
	}{
		{"cluster_state:ok\r\ncluster_slots_ok:16384\r\ncluster_slots_pfail:0\r\ncluster_slots_fail:0\r\ncluster_known_nodes:6\r\n", true, "küme ok, 6 düğüm, 16384 slot"},
		{"cluster_state:ok\r\ncluster_slots_ok:16000\r\ncluster_slots_pfail:384\r\ncluster_slots_fail:0\r\ncluster_known_nodes:6\r\n", true, "küme ok, 6 düğüm, 16000 slot, 384 şüpheli slot"},
		{"cluster_state:fail\r\ncluster_slots_ok:0\r\ncluster_slots_fail:0\r\ncluster_known_nodes:1\r\n", false, "Küme durumu fail (başarısız slot 0, şüpheli 0)"},
		{"cluster_state:ok\r\ncluster_slots_fail:12\r\n", false, "Kümede 12 başarısız slot"},
		{"", false, "Küme durumu okunamadı (CLUSTER INFO)"},
	}
	for _, tc := range cases {
		msg, ok := redisClusterVerdict(parseRedisInfo(tc.txt))
		if ok != tc.ok || msg != tc.msg {
			t.Errorf("%q: (%q,%v), beklenen (%q,%v)", tc.txt, msg, ok, tc.msg, tc.ok)
		}
	}
}

func TestRedisSentinelVerdict(t *testing.T) {
	base := func(kv ...string) map[string]string {
		m := map[string]string{"ip": "10.0.0.5", "port": "6379", "flags": "master", "quorum": "2", "num-other-sentinels": "2", "num-slaves": "2"}
		for i := 0; i+1 < len(kv); i += 2 {
			m[kv[i]] = kv[i+1]
		}
		return m
	}
	cases := []struct {
		name string
		m    map[string]string
		ok   bool
		msg  string
	}{
		{"ok", base(), true, "mymaster asıl sunucusu 10.0.0.5:6379, 2 replika, 3 Sentinel (quorum 2)"},
		{"failover", base("flags", "master,failover_in_progress"), true, "mymaster asıl sunucusu 10.0.0.5:6379, 2 replika, 3 Sentinel (quorum 2), failover sürüyor"},
		{"sdown", base("flags", "s_down,master"), false, "mymaster asıl sunucusu 10.0.0.5:6379 bu Sentinel'e göre çalışmıyor (s_down)"},
		{"odown", base("flags", "s_down,o_down,master"), false, "mymaster asıl sunucusu 10.0.0.5:6379 nesnel olarak çalışmıyor (o_down)"},
		{"disconnected", base("flags", "master,disconnected"), false, "Sentinel mymaster asıl sunucusuna 10.0.0.5:6379 bağlanamıyor"},
		{"quorum", base("num-other-sentinels", "0"), false, "mymaster için 1 Sentinel görünüyor, quorum 2: failover yapılamaz"},
		{"no quorum", base("quorum", ""), false, "Sentinel quorum değeri okunamadı"},
	}
	for _, tc := range cases {
		msg, ok := redisSentinelVerdict("mymaster", tc.m)
		if ok != tc.ok || msg != tc.msg {
			t.Errorf("%s: (%q,%v), beklenen (%q,%v)", tc.name, msg, ok, tc.msg, tc.ok)
		}
	}
}

func TestRedisNormalizeClusterSentinel(t *testing.T) {
	c, _ := Get("redis")
	if _, err := c.Normalize(json.RawMessage(`{"host":"r","cluster_check":true,"db":2}`)); err == nil {
		t.Fatal("küme + db 2 kabul edildi")
	}
	if _, err := c.Normalize(json.RawMessage(`{"host":"r","sentinel_master":"a b"}`)); err == nil {
		t.Fatal("boşluklu asıl adı kabul edildi")
	}
	out, err := c.Normalize(json.RawMessage(`{"host":"r","port":26379,"sentinel_master":" mymaster ","db":3,"key":"k","role":"master","max_memory_pct":50,"cluster_check":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var got RedisConfig
	json.Unmarshal(out, &got)
	if got.SentinelMaster != "mymaster" || got.DB != 0 || got.Key != "" || got.Role != "" || got.MaxMemoryPct != 0 || got.ClusterCheck {
		t.Fatalf("sentinel kipi temizlenmedi: %+v", got)
	}
	if strings.Contains(string(out), "cluster_check") {
		t.Fatalf("boş alan yazıldı: %s", out)
	}
}
