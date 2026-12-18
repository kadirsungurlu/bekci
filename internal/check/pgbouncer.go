package check

import (
	"context"
	"encoding/json"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// PgBouncer izleyicisi (ÜRÜN-172): yönetim konsoluna (sanal "pgbouncer"
// veritabanı) bağlanır ve SHOW POOLS çalıştırır. Konsol yalnız basit sorgu
// kipini anlar; pgx bu yüzden QueryExecModeSimpleProtocol ile açılır.
// Kullanıcı pgbouncer.ini'de admin_users ya da stats_users içinde olmalı.
// Sınırlar: havuzlarda bekleyen istemci toplamı (cl_waiting) ve en uzun
// bekleme (maxwait + maxwait_us); 0 = kapalı.

type PgBouncerConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`        // gizli
	SSLMode    string `json:"sslmode"`         // prefer | disable | require | verify-full
	Pools      string `json:"pools,omitempty"` // virgülle ayrılmış veritabanı adları
	MaxWaiting int    `json:"max_waiting,omitempty"`
	MaxWaitSec int    `json:"max_wait_sec,omitempty"`
}

type pgbouncerChecker struct{}

func init() { Register("pgbouncer", pgbouncerChecker{}) }

func (pgbouncerChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PgBouncerConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 6432
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("PgBouncer kullanıcı adı gerekli")
	}
	c.SSLMode = strings.ToLower(strings.TrimSpace(c.SSLMode))
	if c.SSLMode == "" {
		c.SSLMode = "prefer"
	}
	if !pgSSLModes[c.SSLMode] {
		return nil, invalid("Geçersiz sslmode: %s (prefer, disable, require, verify-full)", c.SSLMode)
	}
	var pools []string
	for _, p := range strings.Split(c.Pools, ",") {
		if p = strings.TrimSpace(p); p != "" {
			pools = append(pools, p)
		}
	}
	if len(pools) > 50 {
		return nil, invalid("En çok 50 havuz adı girilebilir")
	}
	c.Pools = strings.Join(pools, ",")
	if c.MaxWaiting < 0 || c.MaxWaiting > 100000 {
		return nil, invalid("Bekleyen istemci sınırı 0-100000 arasında olmalı")
	}
	if c.MaxWaitSec < 0 || c.MaxWaitSec > 86400 {
		return nil, invalid("En uzun bekleme sınırı 0-86400 sn arasında olmalı")
	}
	return encode(c), nil
}

func (pgbouncerChecker) Target(raw json.RawMessage) string {
	var c PgBouncerConfig
	json.Unmarshal(raw, &c)
	return sqlTarget(c.Username, c.Host, c.Port, "pgbouncer")
}

// pgbPool SHOW POOLS satırının bize gereken kısmı.
type pgbPool struct {
	Database string
	User     string
	Waiting  int64
	MaxWait  float64 // sn
}

func (pgbouncerChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PgBouncerConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	pc := PostgresConfig{Host: c.Host, Port: c.Port, Username: c.Username, Password: c.Password, Database: "pgbouncer", SSLMode: c.SSLMode}
	cfg, err := pgx.ParseConfig(postgresDSN(ctx, pc))
	if err != nil {
		return down("Bağlantı ayarı geçersiz: " + err.Error())
	}
	cfg.DialFunc = netguard.DialContext
	cfg.DefaultQueryExecMode = pgx.QueryExecModeSimpleProtocol
	cfg.StatementCacheCapacity = 0
	cfg.DescriptionCacheCapacity = 0
	start := time.Now()
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return down(describeErr(ctx, err))
	}
	defer conn.Close(context.Background())
	pools, err := pgbShowPools(ctx, conn)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: "SHOW POOLS çalışmadı (kullanıcı admin_users ya da stats_users içinde olmalı): " + describeErr(ctx, err)}
	}
	return pgbouncerVerdict(c, pools, ping)
}

func pgbShowPools(ctx context.Context, conn *pgx.Conn) ([]pgbPool, error) {
	rows, err := conn.Query(ctx, "SHOW POOLS")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := map[string]int{}
	for i, f := range rows.FieldDescriptions() {
		idx[f.Name] = i
	}
	if _, ok := idx["cl_waiting"]; !ok {
		return nil, fmt.Errorf("cl_waiting sütunu yok")
	}
	col := func(vals []any, name string) string {
		if i, ok := idx[name]; ok && i < len(vals) && vals[i] != nil {
			return fmt.Sprint(vals[i])
		}
		return ""
	}
	var out []pgbPool
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		p := pgbPool{Database: col(vals, "database"), User: col(vals, "user")}
		p.Waiting, _ = strconv.ParseInt(col(vals, "cl_waiting"), 10, 64)
		sec, _ := strconv.ParseFloat(col(vals, "maxwait"), 64)
		us, _ := strconv.ParseFloat(col(vals, "maxwait_us"), 64)
		p.MaxWait = sec + us/1e6
		out = append(out, p)
	}
	return out, rows.Err()
}

// pgbouncerVerdict havuz listesini yapılandırmaya göre değerlendirir (saf).
// Yönetim konsolunun kendi "pgbouncer" havuzu sayılmaz.
func pgbouncerVerdict(c PgBouncerConfig, pools []pgbPool, ping int64) Result {
	want := map[string]bool{}
	for _, s := range strings.Split(c.Pools, ",") {
		if s != "" {
			want[s] = true
		}
	}
	found := map[string]bool{}
	var waiting int64
	var maxWait float64
	worst := ""
	n := 0
	for _, p := range pools {
		if p.Database == "pgbouncer" && !want["pgbouncer"] {
			continue
		}
		if len(want) > 0 && !want[p.Database] {
			continue
		}
		found[p.Database] = true
		n++
		waiting += p.Waiting
		if p.MaxWait > maxWait {
			maxWait = p.MaxWait
			worst = p.Database + "/" + p.User
		}
	}
	var missing []string
	for s := range want {
		if !found[s] {
			missing = append(missing, s)
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return Result{Up: false, PingMs: ping, Message: "PgBouncer havuzu bulunamadı: " + strings.Join(missing, ", ")}
	}
	wait := math.Round(maxWait*10) / 10
	if c.MaxWaiting > 0 && waiting > int64(c.MaxWaiting) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PgBouncer: %d bekleyen istemci (sınır %d)", waiting, c.MaxWaiting)}
	}
	if c.MaxWaitSec > 0 && maxWait > float64(c.MaxWaitSec) {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("PgBouncer: en uzun bekleme %.1f sn (sınır %d sn): %s", wait, c.MaxWaitSec, worst)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("PgBouncer: %d havuz, %d bekleyen istemci, en uzun bekleme %.1f sn", n, waiting, wait)}
}
