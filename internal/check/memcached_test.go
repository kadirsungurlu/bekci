package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"
)

// sahteMemc her bağlantıda "stats" bekler, stats() çıktısını yazar.
func sahteMemc(t *testing.T, stats func() string) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				line, _ := bufio.NewReader(c).ReadString('\n')
				if line != "stats\r\n" {
					c.Write([]byte("ERROR\r\n"))
					return
				}
				c.Write([]byte(stats()))
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func memcStatsText(pid, hits, misses, evict, conns, maxc int) string {
	return fmt.Sprintf("STAT pid %d\r\nSTAT version 1.6.29\r\nSTAT curr_connections %d\r\nSTAT max_connections %d\r\nSTAT get_hits %d\r\nSTAT get_misses %d\r\nSTAT evictions %d\r\nEND\r\n",
		pid, conns, maxc, hits, misses, evict)
}

func memcRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := memcachedChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return memcachedChecker{}.Check(ctx, n)
}

func TestMemcachedNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","min_hit_pct":101}`, `{"host":"a","max_evictions_per_min":-1}`} {
		if _, err := (memcachedChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("%s kabul edildi", bad)
		}
	}
	out, err := memcachedChecker{}.Normalize(json.RawMessage(`{"host":" cache "}`))
	if err != nil || !strings.Contains(string(out), `"port":11211`) || !strings.Contains(string(out), `"host":"cache"`) {
		t.Fatalf("varsayılan port: %s %v", out, err)
	}
}

func TestMemcachedCheck(t *testing.T) {
	hits, misses, evict := 900, 100, 0
	port := sahteMemc(t, func() string { return memcStatsText(7, hits, misses, evict, 10, 1024) })
	r := memcRun(t, map[string]any{"host": "127.0.0.1", "port": port, "min_hit_pct": 80})
	if !r.Up || !strings.Contains(r.Message, "isabet %90.0") {
		t.Fatalf("ilk: %+v", r)
	}
	// iki denetim arası: 200 get, 20 isabet -> %10 (açılıştan beri %75 olurdu)
	hits, misses = 920, 280
	r = memcRun(t, map[string]any{"host": "127.0.0.1", "port": port, "min_hit_pct": 80})
	if r.Up || !strings.Contains(r.Message, "İsabet oranı %10.0") {
		t.Fatalf("fark isabeti: %+v", r)
	}
	// bağlantı doluluğu
	bad := sahteMemc(t, func() string { return memcStatsText(1, 0, 0, 0, 950, 1000) })
	r = memcRun(t, map[string]any{"host": "127.0.0.1", "port": bad, "max_conn_pct": 90})
	if r.Up || !strings.Contains(r.Message, "Bağlantı doluluğu %95") {
		t.Fatalf("bağlantı: %+v", r)
	}
	// protokol dışı yanıt
	junk := sahteMemc(t, func() string { return "HTTP/1.1 400 Bad Request\r\n\r\n" })
	r = memcRun(t, map[string]any{"host": "127.0.0.1", "port": junk})
	if r.Up || r.Message != "Yanıt memcached protokolüne uymuyor" {
		t.Fatalf("protokol: %+v", r)
	}
}

func TestMemcachedVerdictEvictions(t *testing.T) {
	c := MemcachedConfig{MaxEvictPerMin: 50}
	st := map[string]string{"version": "1.6", "curr_connections": "3"}
	now := time.Now()
	prev := memcSample{at: now.Add(-2 * time.Minute), evictions: 100}
	cur := memcSample{at: now, evictions: 400}
	if r := memcVerdict(c, st, cur, &prev, 1); r.Up || !strings.Contains(r.Message, "Dakikada 150") {
		t.Fatalf("çıkarma: %+v", r)
	}
	if r := memcVerdict(c, st, cur, nil, 1); !r.Up {
		t.Fatalf("ilk denetimde çıkarma değerlendirilmemeli: %+v", r)
	}
	cur.evictions = 150
	if r := memcVerdict(c, st, cur, &prev, 1); !r.Up {
		t.Fatalf("eşik altı: %+v", r)
	}
}
