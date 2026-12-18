package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/redis/go-redis/v9"
)

// RedisConfig Redis kontrol ayarları.
type RedisConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"` // gizli
	DB       int    `json:"db"`       // veritabanı indeksi
	TLS      bool   `json:"tls"`
	Key      string `json:"key"`      // boşsa sadece PING yapılır
	Expected string `json:"expected"` // boş değilse anahtarın değeri bununla eşleşmeli
	// Role boş değilse INFO replication rolü bununla eşleşmeli ("master" ya da
	// "replica"); replica ise master_link_status up olmalı (ÜRÜN-138).
	Role string `json:"role,omitempty"`
	// MaxMemoryPct 0 kapalı; used_memory / maxmemory (sınır yoksa
	// total_system_memory) yüzdesi bunu aşarsa down.
	MaxMemoryPct int `json:"max_memory_pct,omitempty"`
	// MaxLen 0 kapalı; doluysa Key bir liste/akış/sıralı küme/küme/hash
	// olmalı ve öğe sayısı bunu aşarsa down (kuyruk birikmesi, ÜRÜN-156).
	// Anahtar yoksa uzunluk 0 sayılır.
	MaxLen int64 `json:"max_len,omitempty"`
	// ClusterCheck: CLUSTER INFO cluster_state ok ve cluster_slots_fail 0
	// olmalı (ÜRÜN-181). Kümede yalnız veritabanı 0 vardır.
	ClusterCheck bool `json:"cluster_check,omitempty"`
	// SentinelMaster doluysa adres bir Sentinel'dir: SENTINEL MASTER <ad>
	// ile asıl sunucu s_down/o_down değil ve Sentinel sayısı quorum'a
	// yetiyor olmalı. Anahtar, rol, bellek ve küme denetimleri yok sayılır.
	SentinelMaster string `json:"sentinel_master,omitempty"`
}

// redisMaxLen öğe sayısı sınırının üst ucu.
const redisMaxLen = 1_000_000_000

type redisChecker struct{}

func init() {
	Register("redis", redisChecker{})
	// go-redis, bağlantı denemeleri başarısız olunca kendi logger'ıyla
	// stderr'e yazar; bu paket zaten Türkçe bir sonuç mesajı ürettiğinden
	// çift/gürültülü log oluşmasın diye susturuyoruz.
	redis.SetLogger(noopRedisLogger{})
}

type noopRedisLogger struct{}

func (noopRedisLogger) Printf(context.Context, string, ...any) {}

func (redisChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RedisConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 6379
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.DB < 0 || c.DB > 15 {
		return nil, invalid("Veritabanı indeksi 0-15 arasında olmalı")
	}
	switch r := strings.ToLower(strings.TrimSpace(c.Role)); r {
	case "":
		c.Role = ""
	case "master", "primary":
		c.Role = "master"
	case "replica", "slave":
		c.Role = "replica"
	default:
		return nil, invalid("Rol master ya da replica olmalı")
	}
	if c.MaxMemoryPct < 0 || c.MaxMemoryPct > 100 {
		return nil, invalid("Bellek eşiği 0-100 arasında olmalı")
	}
	if c.MaxLen < 0 || c.MaxLen > redisMaxLen {
		return nil, invalid("Uzunluk sınırı 0-1000000000 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	c.SentinelMaster = strings.TrimSpace(c.SentinelMaster)
	if c.SentinelMaster != "" {
		if len(c.SentinelMaster) > 128 || strings.ContainsAny(c.SentinelMaster, " \t\r\n") {
			return nil, invalid("Sentinel asıl adı boşluksuz ve en çok 128 karakter olmalı")
		}
		c.DB, c.Key, c.Expected, c.Role, c.MaxMemoryPct, c.MaxLen, c.ClusterCheck = 0, "", "", "", 0, 0, false
		return encode(c), nil
	}
	if c.ClusterCheck && c.DB != 0 {
		return nil, invalid("Küme denetiminde veritabanı indeksi 0 olmalı")
	}
	c.Key = strings.TrimSpace(c.Key)
	if c.MaxLen > 0 && c.Key == "" {
		return nil, invalid("Uzunluk sınırı için anahtar gerekli")
	}
	if c.Key == "" || c.MaxLen > 0 {
		c.Expected = ""
	}
	return encode(c), nil
}

func (redisChecker) Target(raw json.RawMessage) string {
	var c RedisConfig
	json.Unmarshal(raw, &c)
	target := sqlTarget(c.Username, c.Host, c.Port, "")
	if c.DB != 0 {
		target += fmt.Sprintf("/%d", c.DB)
	}
	return target
}

func (redisChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c RedisConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	dg := newDiag("redis", raw, redisChecker{}.Target(raw)).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	opts := &redis.Options{
		Addr:         net.JoinHostPort(c.Host, strconv.Itoa(c.Port)),
		Username:     c.Username,
		Password:     c.Password,
		DB:           c.DB,
		Dialer:       netguard.DialContext,
		DialTimeout:  remainingTimeout(ctx),
		ReadTimeout:  remainingTimeout(ctx),
		WriteTimeout: remainingTimeout(ctx),
	}
	if c.TLS {
		opts.TLSConfig = &tls.Config{ServerName: c.Host}
	}
	if c.SentinelMaster != "" {
		return redisSentinelCheck(ctx, c, opts, dg)
	}
	client := redis.NewClient(opts)
	defer client.Close()

	start := time.Now()
	if _, err := client.Ping(ctx).Result(); err != nil {
		dg.failConn(ctx, err)
		return down(describeErr(ctx, err))
	}
	ping := msSince(start)

	var extra string
	if c.Role != "" || c.MaxMemoryPct > 0 {
		sec := "replication"
		if c.MaxMemoryPct > 0 {
			sec = "default"
		}
		if c.Role == "" {
			sec = "memory"
		}
		txt, err := client.Info(ctx, sec).Result()
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			if strings.Contains(strings.ToLower(err.Error()), "noperm") {
				return down("INFO okunamadı: ACL kullanıcısına +info izni verin")
			}
			return down(fmt.Sprintf("INFO okunamadı: %s", describeErr(ctx, err)))
		}
		msg, ok := redisInfoVerdict(c, parseRedisInfo(txt))
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			r := down(msg)
			r.PingMs = ping
			return r
		}
		extra = "; " + msg
	}
	if c.ClusterCheck {
		txt, err := client.ClusterInfo(ctx).Result()
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			low := strings.ToLower(err.Error())
			switch {
			case strings.Contains(low, "noperm"):
				return down("CLUSTER INFO okunamadı: ACL kullanıcısına +cluster|info izni verin")
			case strings.Contains(low, "cluster support disabled"):
				return down("Sunucu küme kipinde değil (cluster-enabled no)")
			}
			return down(fmt.Sprintf("CLUSTER INFO okunamadı: %s", describeErr(ctx, err)))
		}
		msg, ok := redisClusterVerdict(parseRedisInfo(txt))
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			r := down(msg)
			r.PingMs = ping
			return r
		}
		extra += "; " + msg
	}

	if c.Key == "" {
		return Result{Up: true, PingMs: ping, Message: "PONG" + extra}
	}
	if c.MaxLen > 0 {
		typ, err := client.Type(ctx, c.Key).Result()
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			return down(describeErr(ctx, err))
		}
		var n int64
		if cmd := redisLenCmd(typ); cmd != "" {
			n, err = client.Do(ctx, cmd, c.Key).Int64()
			if err != nil {
				dg.fail(ctx, PhaseQuery, err)
				return down(describeErr(ctx, err))
			}
		}
		msg, ok := redisLenVerdict(c, typ, n)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			r := down(msg)
			r.PingMs = ping
			return r
		}
		return Result{Up: true, PingMs: ping, Message: msg + extra}
	}

	val, err := client.Get(ctx, c.Key).Result()
	if err == redis.Nil {
		dg.failClass(PhaseQuery, ClassNotFound)
		return down(fmt.Sprintf("Anahtar bulunamadı: %s", c.Key))
	}
	if err != nil {
		dg.fail(ctx, PhaseQuery, err)
		return down(describeErr(ctx, err))
	}
	if c.Expected != "" && val != c.Expected {
		dg.failClass(PhaseResponse, ClassMismatch)
		return down(fmt.Sprintf("Beklenmeyen değer: %q (beklenen: %q)", truncate(val, 80), c.Expected))
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Anahtar bulundu: %s", c.Key) + extra}
}

// parseRedisInfo INFO çıktısını alan -> değer eşlemine çevirir.
func parseRedisInfo(txt string) map[string]string {
	m := map[string]string{}
	for _, ln := range strings.Split(txt, "\n") {
		ln = strings.TrimSpace(ln)
		if ln == "" || ln[0] == '#' {
			continue
		}
		if k, v, ok := strings.Cut(ln, ":"); ok {
			m[k] = v
		}
	}
	return m
}

// redisInfoVerdict rol ve bellek beklentisini denetler; ok=false ise msg
// down iletisidir, değilse başarı iletisine eklenecek özettir.
func redisInfoVerdict(c RedisConfig, info map[string]string) (string, bool) {
	var parts []string
	if c.Role != "" {
		role := info["role"]
		if role == "slave" {
			role = "replica"
		}
		if role == "" {
			return "Redis rolü okunamadı (INFO replication)", false
		}
		if role != c.Role {
			return fmt.Sprintf("Redis rolü %s (beklenen: %s)", role, c.Role), false
		}
		if role == "replica" {
			if st := info["master_link_status"]; st != "up" {
				if s, err := strconv.Atoi(info["master_link_down_since_seconds"]); err == nil && s >= 0 {
					return fmt.Sprintf("Ana sunucu bağlantısı kopuk (%d sn)", s), false
				}
				return "Ana sunucu bağlantısı kopuk", false
			}
			parts = append(parts, "replika, ana bağlantı açık")
		} else {
			n, _ := strconv.Atoi(info["connected_slaves"])
			parts = append(parts, fmt.Sprintf("master, %d replika", n))
		}
	}
	if c.MaxMemoryPct > 0 {
		used, err := strconv.ParseFloat(info["used_memory"], 64)
		if err != nil {
			return "Redis bellek kullanımı okunamadı (INFO memory)", false
		}
		limit, _ := strconv.ParseFloat(info["maxmemory"], 64)
		if limit <= 0 {
			limit, _ = strconv.ParseFloat(info["total_system_memory"], 64)
		}
		if limit <= 0 {
			return "Redis bellek sınırı okunamadı (maxmemory ve total_system_memory yok)", false
		}
		pct := used * 100 / limit
		if pct > float64(c.MaxMemoryPct) {
			return fmt.Sprintf("Redis belleği %%%.0f dolu (sınır %%%d)", pct, c.MaxMemoryPct), false
		}
		parts = append(parts, fmt.Sprintf("bellek %%%.0f", pct))
	}
	return strings.Join(parts, "; "), true
}

// redisLenCmd anahtar türüne göre öğe sayısı komutu; none ve desteklenmeyen
// türde boş.
func redisLenCmd(typ string) string {
	switch typ {
	case "list":
		return "LLEN"
	case "stream":
		return "XLEN"
	case "zset":
		return "ZCARD"
	case "set":
		return "SCARD"
	case "hash":
		return "HLEN"
	}
	return ""
}

// redisLenVerdict öğe sayısı sınırını değerlendirir (saf).
func redisLenVerdict(c RedisConfig, typ string, n int64) (string, bool) {
	if typ == "none" {
		return fmt.Sprintf("Anahtar yok, uzunluk 0: %s", c.Key), true
	}
	if redisLenCmd(typ) == "" {
		return fmt.Sprintf("Anahtar türü %s, uzunluk ölçülemez (list, stream, zset, set, hash): %s", typ, c.Key), false
	}
	if n > c.MaxLen {
		return fmt.Sprintf("%s uzunluğu %d (sınır %d)", c.Key, n, c.MaxLen), false
	}
	return fmt.Sprintf("%s uzunluğu %d (sınır %d)", c.Key, n, c.MaxLen), true
}

// redisClusterVerdict CLUSTER INFO çıktısını değerlendirir (saf).
func redisClusterVerdict(info map[string]string) (string, bool) {
	st := info["cluster_state"]
	if st == "" {
		return "Küme durumu okunamadı (CLUSTER INFO)", false
	}
	fail, _ := strconv.Atoi(info["cluster_slots_fail"])
	pfail, _ := strconv.Atoi(info["cluster_slots_pfail"])
	ok, _ := strconv.Atoi(info["cluster_slots_ok"])
	nodes, _ := strconv.Atoi(info["cluster_known_nodes"])
	if st != "ok" {
		return fmt.Sprintf("Küme durumu %s (başarısız slot %d, şüpheli %d)", st, fail, pfail), false
	}
	if fail > 0 {
		return fmt.Sprintf("Kümede %d başarısız slot", fail), false
	}
	msg := fmt.Sprintf("küme ok, %d düğüm, %d slot", nodes, ok)
	if pfail > 0 {
		msg += fmt.Sprintf(", %d şüpheli slot", pfail)
	}
	return msg, true
}

// redisSentinelCheck adresteki Sentinel'e asıl sunucunun durumunu sorar.
func redisSentinelCheck(ctx context.Context, c RedisConfig, opts *redis.Options, dg *diagRun) Result {
	opts.DB = 0
	sc := redis.NewSentinelClient(opts)
	defer sc.Close()
	start := time.Now()
	if _, err := sc.Ping(ctx).Result(); err != nil {
		dg.failConn(ctx, err)
		return down(describeErr(ctx, err))
	}
	ping := msSince(start)
	m, err := sc.Master(ctx, c.SentinelMaster).Result()
	if err != nil {
		dg.fail(ctx, PhaseQuery, err)
		low := strings.ToLower(err.Error())
		switch {
		case strings.Contains(low, "no such master"):
			r := down(fmt.Sprintf("Sentinel bu asıl adı izlemiyor: %s", c.SentinelMaster))
			r.PingMs = ping
			return r
		case strings.Contains(low, "unknown command"):
			return down("Adres bir Sentinel değil (SENTINEL komutu yok)")
		}
		return down(fmt.Sprintf("SENTINEL MASTER okunamadı: %s", describeErr(ctx, err)))
	}
	msg, ok := redisSentinelVerdict(c.SentinelMaster, m)
	if !ok {
		dg.failClass(PhaseResponse, ClassMismatch)
		r := down(msg)
		r.PingMs = ping
		return r
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

// redisSentinelVerdict SENTINEL MASTER yanıtını değerlendirir (saf).
func redisSentinelVerdict(name string, m map[string]string) (string, bool) {
	flags := map[string]bool{}
	for _, f := range strings.Split(m["flags"], ",") {
		flags[strings.TrimSpace(f)] = true
	}
	addr := net.JoinHostPort(m["ip"], m["port"])
	if m["ip"] == "" {
		addr = "?"
	}
	switch {
	case flags["o_down"]:
		return fmt.Sprintf("%s asıl sunucusu %s nesnel olarak çalışmıyor (o_down)", name, addr), false
	case flags["s_down"]:
		return fmt.Sprintf("%s asıl sunucusu %s bu Sentinel'e göre çalışmıyor (s_down)", name, addr), false
	case flags["disconnected"]:
		return fmt.Sprintf("Sentinel %s asıl sunucusuna %s bağlanamıyor", name, addr), false
	}
	q, err := strconv.Atoi(m["quorum"])
	if err != nil {
		return "Sentinel quorum değeri okunamadı", false
	}
	others, _ := strconv.Atoi(m["num-other-sentinels"])
	if others+1 < q {
		return fmt.Sprintf("%s için %d Sentinel görünüyor, quorum %d: failover yapılamaz", name, others+1, q), false
	}
	reps, _ := strconv.Atoi(m["num-slaves"])
	msg := fmt.Sprintf("%s asıl sunucusu %s, %d replika, %d Sentinel (quorum %d)", name, addr, reps, others+1, q)
	if flags["failover_in_progress"] {
		msg += ", failover sürüyor"
	}
	return msg, true
}
