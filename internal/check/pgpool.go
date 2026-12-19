package check

import (
	"context"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Pgpool-II izleyicisi (ÜRÜN-233): Pgpool'un PostgreSQL portuna (varsayılan
// 9999) bağlanıp SHOW POOL_NODES çalıştırır. Pgpool bu komutu kendisi yanıtlar
// (arka uca gitmez); basit sorgu kipi kullanılır. status down ya da quarantine
// olan düğüm sayısı sınırı aşarsa, çalışan birincil (primary/main) düğüm
// kalmazsa ya da isteğe bağlı replikasyon gecikmesi (replication_delay,
// bayt) sınırı aşarsa çalışmıyor sayılır. unused düğümler sayılmaz.

type PgpoolConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	Username    string `json:"username"`
	Password    string `json:"password"` // gizli
	Database    string `json:"database,omitempty"`
	SSLMode     string `json:"sslmode"`
	MaxDown     int    `json:"max_down,omitempty"`
	MaxDelayMB  int    `json:"max_delay_mb,omitempty"`
	CheckPgDown bool   `json:"check_pg_status,omitempty"`
}

type pgpoolChecker struct{}

func init() { Register("pgpool", pgpoolChecker{}) }

func (pgpoolChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PgpoolConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 9999
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("Pgpool kullanıcı adı gerekli")
	}
	c.Database = strings.TrimSpace(c.Database)
	if c.Database == "" {
		c.Database = "postgres"
	}
	c.SSLMode = strings.ToLower(strings.TrimSpace(c.SSLMode))
	if c.SSLMode == "" {
		c.SSLMode = "prefer"
	}
	if !pgSSLModes[c.SSLMode] {
		return nil, invalid("Geçersiz sslmode: %s (prefer, disable, require, verify-full)", c.SSLMode)
	}
	if c.MaxDown < 0 || c.MaxDown > 1000 {
		return nil, invalid("Çalışmayan düğüm sınırı 0-1000 arasında olmalı")
	}
	if c.MaxDelayMB < 0 || c.MaxDelayMB > 1000000 {
		return nil, invalid("Replikasyon gecikmesi sınırı 0-1000000 MB arasında olmalı")
	}
	return encode(c), nil
}

func (pgpoolChecker) Target(raw json.RawMessage) string {
	var c PgpoolConfig
	json.Unmarshal(raw, &c)
	return sqlTarget(c.Username, c.Host, c.Port, c.Database)
}

// pgpoolNode SHOW POOL_NODES satırının bize gereken kısmı.
type pgpoolNode struct {
	ID       string
	Host     string
	Port     string
	Status   string // up | waiting | down | quarantine | unused
	PgStatus string // 4.3+: gerçek arka uç durumu
	Role     string // primary | standby | main | replica
	Delay    string // replication_delay (bayt; delay_threshold_by_time ile sn)
}

func (pgpoolChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c PgpoolConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	pc := PostgresConfig{Host: c.Host, Port: c.Port, Username: c.Username, Password: c.Password, Database: c.Database, SSLMode: c.SSLMode}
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
	nodes, err := pgpoolShowNodes(ctx, conn)
	ping := time.Since(start).Milliseconds()
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: "SHOW POOL_NODES çalışmadı (adres Pgpool portu mu? varsayılan 9999): " + describeErr(ctx, err)}
	}
	msg, ok := pgpoolVerdict(c, nodes)
	return Result{Up: ok, PingMs: ping, Message: msg}
}

func pgpoolShowNodes(ctx context.Context, conn *pgx.Conn) ([]pgpoolNode, error) {
	rows, err := conn.Query(ctx, "SHOW POOL_NODES")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	idx := map[string]int{}
	for i, f := range rows.FieldDescriptions() {
		idx[f.Name] = i
	}
	if _, ok := idx["status"]; !ok {
		return nil, fmt.Errorf("status sütunu yok")
	}
	col := func(vals []any, name string) string {
		if i, ok := idx[name]; ok && i < len(vals) && vals[i] != nil {
			return strings.TrimSpace(fmt.Sprint(vals[i]))
		}
		return ""
	}
	var out []pgpoolNode
	for rows.Next() {
		vals, err := rows.Values()
		if err != nil {
			return nil, err
		}
		out = append(out, pgpoolNode{
			ID: col(vals, "node_id"), Host: col(vals, "hostname"), Port: col(vals, "port"),
			Status: col(vals, "status"), PgStatus: col(vals, "pg_status"), Role: col(vals, "role"),
			Delay: col(vals, "replication_delay"),
		})
	}
	return out, rows.Err()
}

func (n pgpoolNode) name() string {
	return fmt.Sprintf("#%s %s:%s", n.ID, n.Host, n.Port)
}

// pgpoolVerdict düğüm listesinden kararı verir (saf).
func pgpoolVerdict(c PgpoolConfig, nodes []pgpoolNode) (string, bool) {
	var bad []string
	total, up, primary := 0, 0, false
	var worstDelay int64
	worst := ""
	for _, n := range nodes {
		st := strings.ToLower(n.Status)
		if st == "unused" {
			continue
		}
		total++
		pg := strings.ToLower(n.PgStatus)
		healthy := st == "up" || st == "waiting"
		if healthy && c.CheckPgDown && pg == "down" {
			healthy = false
			st = "pg_status down"
		}
		if !healthy {
			bad = append(bad, n.name()+" "+st)
			continue
		}
		up++
		role := strings.ToLower(n.Role)
		if role == "primary" || role == "main" {
			primary = true
			continue
		}
		if d, err := strconv.ParseInt(n.Delay, 10, 64); err == nil && d > worstDelay {
			worstDelay = d
			worst = n.name()
		}
	}
	if total == 0 {
		return "Pgpool'da kullanılan arka uç düğümü yok (backend_hostname tanımlı değil)", false
	}
	if !primary {
		if len(bad) > 0 {
			return fmt.Sprintf("Pgpool'da çalışan birincil düğüm yok (%s)", proxysqlShort(bad)), false
		}
		return "Pgpool'da çalışan birincil düğüm yok", false
	}
	if len(bad) > c.MaxDown {
		return fmt.Sprintf("Pgpool çalışmayan düğüm sayısı %d (sınır %d): %s", len(bad), c.MaxDown, proxysqlShort(bad)), false
	}
	if c.MaxDelayMB > 0 && worstDelay > int64(c.MaxDelayMB)*1024*1024 {
		return fmt.Sprintf("Pgpool replikasyon gecikmesi %.1f MB (sınır %d MB): %s", float64(worstDelay)/1048576, c.MaxDelayMB, worst), false
	}
	if len(bad) > 0 {
		return fmt.Sprintf("Pgpool sağlıklı: %d/%d düğüm çalışıyor, birincil var (%s)", up, total, proxysqlShort(bad)), true
	}
	return fmt.Sprintf("Pgpool sağlıklı: %d/%d düğüm çalışıyor, birincil var", up, total), true
}
