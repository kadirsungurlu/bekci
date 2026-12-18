package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Memcached izleyicisi (ÜRÜN-149): düz metin protokolünde "stats" komutu.
//   - yanıt gelmezse ya da protokole uymazsa çalışmıyor,
//   - min_hit_pct > 0: isabet oranı (get_hits / get_hits+get_misses) bunun altındaysa
//     çalışmıyor; iki denetim arasındaki farktan (en az 100 get), yoksa açılıştan beri,
//   - max_evictions_per_min > 0: iki denetim arasındaki evictions artışı dakikada bunu aşarsa,
//   - max_conn_pct > 0: curr_connections / max_connections yüzdesi bunu aşarsa.
// SASL (ikili protokol) desteklenmez; memcached genelde yalnız iç ağda dinler.

type MemcachedConfig struct {
	Host           string `json:"host"`
	Port           int    `json:"port"`
	MinHitPct      int    `json:"min_hit_pct,omitempty"`
	MaxEvictPerMin int    `json:"max_evictions_per_min,omitempty"`
	MaxConnPct     int    `json:"max_conn_pct,omitempty"`
}

type memcachedChecker struct{}

func init() { Register("memcached", memcachedChecker{}) }

func (memcachedChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MemcachedConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 11211
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.MinHitPct < 0 || c.MinHitPct > 100 || c.MaxConnPct < 0 || c.MaxConnPct > 100 {
		return nil, invalid("Yüzde eşikleri 0-100 arasında olmalı")
	}
	if c.MaxEvictPerMin < 0 || c.MaxEvictPerMin > 10000000 {
		return nil, invalid("Dakikalık çıkarma eşiği 0-10000000 arasında olmalı")
	}
	return encode(c), nil
}

func (memcachedChecker) Target(raw json.RawMessage) string {
	var c MemcachedConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// memcSample iki denetim arası fark için son değerler (sunucu başına, bellekte).
type memcSample struct {
	at        time.Time
	pid       string
	hits      uint64
	misses    uint64
	evictions uint64
}

var memcPrev = struct {
	sync.Mutex
	m map[string]memcSample
}{m: map[string]memcSample{}}

func (memcachedChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MemcachedConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	start := time.Now()
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	if _, err := conn.Write([]byte("stats\r\n")); err != nil {
		return down(describeErr(ctx, err))
	}
	st, err := readMemcStats(bufio.NewReader(conn))
	ping := msSince(start)
	if err != nil {
		if ctx.Err() != nil {
			return down(describeErr(ctx, err))
		}
		return Result{Up: false, PingMs: ping, Message: "Yanıt memcached protokolüne uymuyor"}
	}
	now := time.Now()
	memcPrev.Lock()
	prev, had := memcPrev.m[addr]
	cur := memcSample{at: now, pid: st["pid"], hits: memcU(st, "get_hits"), misses: memcU(st, "get_misses"), evictions: memcU(st, "evictions")}
	memcPrev.m[addr] = cur
	memcPrev.Unlock()
	if had && (prev.pid != cur.pid || cur.hits < prev.hits || cur.misses < prev.misses || cur.evictions < prev.evictions) {
		had = false // yeniden başlamış: sayaçlar sıfırlandı
	}
	var p *memcSample
	if had {
		p = &prev
	}
	return memcVerdict(c, st, cur, p, ping)
}

// readMemcStats "STAT ad değer" satırlarını END'e kadar okur.
func readMemcStats(r *bufio.Reader) (map[string]string, error) {
	st := map[string]string{}
	for i := 0; i < 1000; i++ {
		line, err := r.ReadString('\n')
		if err != nil {
			return nil, err
		}
		line = strings.TrimRight(line, "\r\n")
		if line == "END" {
			if len(st) == 0 {
				return nil, fmt.Errorf("empty stats")
			}
			return st, nil
		}
		f := strings.SplitN(line, " ", 3)
		if len(f) != 3 || f[0] != "STAT" {
			return nil, fmt.Errorf("unexpected line")
		}
		st[f[1]] = f[2]
	}
	return nil, fmt.Errorf("stats too long")
}

func memcU(st map[string]string, k string) uint64 {
	v, _ := strconv.ParseUint(st[k], 10, 64)
	return v
}

// memcVerdict saf karar; prev yoksa (ilk denetim, yeniden başlama) fark gerektiren
// eşikler açılıştan beri değerle (isabet) ya da hiç (çıkarma) değerlendirilir.
func memcVerdict(c MemcachedConfig, st map[string]string, cur memcSample, prev *memcSample, ping int64) Result {
	ver := st["version"]
	if ver == "" {
		ver = "?"
	}
	conns := memcU(st, "curr_connections")
	maxConns := memcU(st, "max_connections")
	if c.MaxConnPct > 0 && maxConns > 0 {
		pct := float64(conns) * 100 / float64(maxConns)
		if pct > float64(c.MaxConnPct) {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Bağlantı doluluğu %%%.0f (%d / %d), sınır %%%d", pct, conns, maxConns, c.MaxConnPct)}
		}
	}
	hits, gets := cur.hits, cur.hits+cur.misses
	if prev != nil && (cur.hits-prev.hits)+(cur.misses-prev.misses) >= 100 {
		hits, gets = cur.hits-prev.hits, (cur.hits-prev.hits)+(cur.misses-prev.misses)
	}
	hitPct := -1.0
	if gets >= 100 {
		hitPct = float64(hits) * 100 / float64(gets)
	}
	if c.MinHitPct > 0 && hitPct >= 0 && hitPct < float64(c.MinHitPct) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("İsabet oranı %%%.1f, en az %%%d gerekli", hitPct, c.MinHitPct)}
	}
	if c.MaxEvictPerMin > 0 && prev != nil {
		if mins := cur.at.Sub(prev.at).Minutes(); mins > 0 {
			rate := float64(cur.evictions-prev.evictions) / mins
			if rate > float64(c.MaxEvictPerMin) {
				return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Dakikada %.0f nesne bellekten çıkarılıyor, sınır %d", rate, c.MaxEvictPerMin)}
			}
		}
	}
	if hitPct >= 0 {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Memcached %s: %d bağlantı, isabet %%%.1f", ver, conns, hitPct)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Memcached %s: %d bağlantı", ver, conns)}
}
