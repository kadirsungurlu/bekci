package check

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"net/url"
	"strconv"
	"strings"
	"time"

	// pgx sürücüsünü database/sql'e "pgx" adıyla kaydeder.
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/stdlib"
)

// PostgresConfig PostgreSQL kontrol ayarları.
type PostgresConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"` // gizli
	Database string `json:"database"` // boşsa kullanıcı adı ile aynı varsayılır
	Query    string `json:"query"`    // boşsa "SELECT 1"
	Expected string `json:"expected"` // boş değilse ilk satırın ilk sütunu bunu eşleşmeli
	SSLMode  string `json:"sslmode"`  // prefer | disable | require | verify-full
	// ReplicaMaxLagSec > 0: sunucu replika olmalı ve yeniden oynatma gecikmesi
	// bu kadar saniyeyi aşmamalı (ÜRÜN-136). Sunucu birincilse DOWN.
	ReplicaMaxLagSec int `json:"replica_max_lag_sec,omitempty"`
	// PrimaryMinReplicas > 0: sunucu birincil olmalı ve en az bu kadar
	// replika akış (streaming) durumunda bağlı olmalı. Sunucu replikaysa DOWN.
	PrimaryMinReplicas int `json:"primary_min_replicas,omitempty"`
	// MaxConnPct > 0: istemci bağlantısı / max_connections yüzdesi bu sınırı
	// aşarsa DOWN (ÜRÜN-146).
	MaxConnPct int `json:"max_conn_pct,omitempty"`
	// MaxXactSec > 0: en uzun açık işlem (idle in transaction dahil) bu kadar
	// saniyeyi aşarsa DOWN (ÜRÜN-146).
	MaxXactSec int `json:"max_xact_sec,omitempty"`
	// MaxXIDAgePct > 0: en yaşlı veritabanının age(datfrozenxid) değeri
	// 2^31 (sarma sınırı) değerinin bu yüzdesini aşarsa DOWN (ÜRÜN-182).
	MaxXIDAgePct int `json:"max_xid_age_pct,omitempty"`
}

// prefer: mümkünse TLS kullanılır, sunucu desteklemiyorsa düz bağlantıya
// düşer (libpq'nun varsayılan davranışı). Sıkı bir doğrulama gerekiyorsa
// verify-full seçilmeli.
var pgSSLModes = map[string]bool{"prefer": true, "disable": true, "require": true, "verify-full": true}

type postgresChecker struct{}

func init() { Register("postgres", postgresChecker{}) }

func (postgresChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c PostgresConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 5432
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	c.Database = strings.TrimSpace(c.Database)
	c.Query = strings.TrimSpace(c.Query)
	if c.Query == "" {
		c.Query = "SELECT 1"
	}
	c.SSLMode = strings.ToLower(strings.TrimSpace(c.SSLMode))
	if c.SSLMode == "" {
		c.SSLMode = "prefer"
	}
	if !pgSSLModes[c.SSLMode] {
		return nil, invalid("Geçersiz sslmode: %s (prefer, disable, require, verify-full)", c.SSLMode)
	}
	if c.ReplicaMaxLagSec < 0 || c.ReplicaMaxLagSec > 86400 {
		return nil, invalid("Replika gecikme sınırı 0-86400 sn arasında olmalı")
	}
	if c.PrimaryMinReplicas < 0 || c.PrimaryMinReplicas > 100 {
		return nil, invalid("En az replika sayısı 0-100 arasında olmalı")
	}
	if c.ReplicaMaxLagSec > 0 && c.PrimaryMinReplicas > 0 {
		return nil, invalid("Replika gecikmesi ve birincil replika sayısı birlikte seçilemez")
	}
	if c.MaxConnPct < 0 || c.MaxConnPct > 100 {
		return nil, invalid("Bağlantı yüzdesi sınırı 0-100 arasında olmalı")
	}
	if c.MaxXactSec < 0 || c.MaxXactSec > 86400 {
		return nil, invalid("Açık işlem süresi sınırı 0-86400 sn arasında olmalı")
	}
	if c.MaxXIDAgePct < 0 || c.MaxXIDAgePct > 100 {
		return nil, invalid("XID yaşı sınırı 0-100 arasında olmalı")
	}
	return encode(c), nil
}

func (postgresChecker) Target(raw json.RawMessage) string {
	var c PostgresConfig
	json.Unmarshal(raw, &c)
	return sqlTarget(c.Username, c.Host, c.Port, c.Database)
}

func (postgresChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c PostgresConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	dg := newDiag("postgres", raw, sqlTarget(c.Username, c.Host, c.Port, c.Database)).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	pcfg, err := pgx.ParseConfig(postgresDSN(ctx, c))
	if err != nil {
		dg.fail(ctx, PhaseConfig, err)
		return down("Bağlantı ayarı geçersiz: " + err.Error())
	}
	pcfg.DialFunc = netguard.DialContext
	db := stdlib.OpenDB(*pcfg)
	defer db.Close()
	db.SetMaxOpenConns(1)
	db.SetMaxIdleConns(1)
	db.SetConnMaxLifetime(0)

	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		dg.failConn(ctx, err)
		return down(describeErr(ctx, err))
	}
	res = runSQLQuery(ctx, dg, db, start, c.Query, c.Expected)
	if !res.Up {
		return res
	}
	if c.ReplicaMaxLagSec > 0 || c.PrimaryMinReplicas > 0 {
		msg, ok := pgReplication(ctx, db, c)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
		res.Message += "; " + msg
	}
	if c.MaxConnPct > 0 || c.MaxXactSec > 0 {
		msg, ok := pgLoad(ctx, db, c)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
		res.Message += "; " + msg
	}
	if c.MaxXIDAgePct > 0 {
		msg, ok := pgXIDAge(ctx, db, c)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
		res.Message += "; " + msg
	}
	return res
}

// pgXIDWrap işlem kimliği sarma sınırı (2^31).
const pgXIDWrap = 1 << 31

// pgXIDAgeSQL en yaşlı (age(datfrozenxid) en büyük) veritabanını okur;
// pg_database herkese okunur, ek yetki gerekmez.
const pgXIDAgeSQL = `SELECT datname, age(datfrozenxid)::bigint FROM pg_database ORDER BY 2 DESC LIMIT 1`

// pgXIDAgeVerdict saf karar: yaşın sarma sınırına oranı.
func pgXIDAgeVerdict(c PostgresConfig, name string, age int64) (string, bool) {
	if age < 0 {
		age = 0
	}
	pct := float64(age) * 100 / pgXIDWrap
	if pct > float64(c.MaxXIDAgePct) {
		return fmt.Sprintf("XID yaşı %%%.1f (%s: %d, sınır %%%d); VACUUM FREEZE gerekli", pct, name, age, c.MaxXIDAgePct), false
	}
	return fmt.Sprintf("XID yaşı %%%.1f (%s)", pct, name), true
}

func pgXIDAge(ctx context.Context, db *sql.DB, c PostgresConfig) (string, bool) {
	var name string
	var age int64
	if err := db.QueryRowContext(ctx, pgXIDAgeSQL).Scan(&name, &age); err != nil {
		return "XID yaşı okunamadı: " + describeErr(ctx, err), false
	}
	return pgXIDAgeVerdict(c, name, age)
}

// pgLoadSQL istemci bağlantı sayısını, max_connections değerini, bu bağlantı
// dışındaki en uzun açık işlemin süresini (sn; yoksa NULL) ve durumu
// görünmeyen (başka kullanıcının, pg_monitor yok) istemci bağlantılarını okur.
const pgLoadSQL = `SELECT
  (SELECT count(*) FROM pg_stat_activity WHERE backend_type = 'client backend'),
  current_setting('max_connections')::int,
  (SELECT EXTRACT(EPOCH FROM now() - min(xact_start))::float8 FROM pg_stat_activity
     WHERE backend_type = 'client backend' AND xact_start IS NOT NULL AND pid <> pg_backend_pid()),
  (SELECT count(*) FROM pg_stat_activity WHERE backend_type = 'client backend' AND state IS NULL)`

// pgLoadVerdict saf karar: bağlantı yüzdesi ve en uzun açık işlem.
func pgLoadVerdict(c PostgresConfig, conns, maxConn int, xact *float64, hidden int) (string, bool) {
	var parts []string
	if c.MaxConnPct > 0 {
		pct := 0
		if maxConn > 0 {
			pct = int(float64(conns)*100/float64(maxConn) + 0.5)
		}
		if pct > c.MaxConnPct {
			return fmt.Sprintf("Bağlantı %d/%d (%%%d, sınır %%%d)", conns, maxConn, pct, c.MaxConnPct), false
		}
		parts = append(parts, fmt.Sprintf("bağlantı %d/%d (%%%d)", conns, maxConn, pct))
	}
	if c.MaxXactSec > 0 {
		sec := 0
		if xact != nil && *xact > 0 {
			sec = int(*xact)
		}
		if sec > c.MaxXactSec {
			return fmt.Sprintf("En uzun açık işlem %d sn (sınır %d sn)", sec, c.MaxXactSec), false
		}
		if hidden > 0 {
			parts = append(parts, fmt.Sprintf("en uzun işlem %d sn (%d bağlantı görünmüyor, kullanıcıya pg_monitor yetkisi verin)", sec, hidden))
		} else {
			parts = append(parts, fmt.Sprintf("en uzun işlem %d sn", sec))
		}
	}
	return strings.Join(parts, "; "), true
}

func pgLoad(ctx context.Context, db *sql.DB, c PostgresConfig) (string, bool) {
	var conns, maxConn, hidden int
	var xact sql.NullFloat64
	if err := db.QueryRowContext(ctx, pgLoadSQL).Scan(&conns, &maxConn, &xact, &hidden); err != nil {
		return "Bağlantı durumu okunamadı: " + describeErr(ctx, err), false
	}
	var xp *float64
	if xact.Valid {
		xp = &xact.Float64
	}
	return pgLoadVerdict(c, conns, maxConn, xp, hidden)
}

// pgReplicationSQL rolü, replika gecikmesini (sn; alınan ve oynatılan WAL
// aynıysa 0, hiç oynatma yoksa NULL) ve birincildeki replika sayılarını tek
// sorguda okur. state sütunu pg_monitor yetkisi olmayan kullanıcıya NULL döner.
const pgReplicationSQL = `SELECT pg_is_in_recovery(),
  CASE WHEN NOT pg_is_in_recovery() THEN NULL
       WHEN pg_last_wal_receive_lsn() IS NOT NULL AND pg_last_wal_receive_lsn() = pg_last_wal_replay_lsn() THEN 0
       ELSE EXTRACT(EPOCH FROM now() - pg_last_xact_replay_timestamp())::float8 END,
  (SELECT count(*) FROM pg_stat_replication WHERE state = 'streaming'),
  (SELECT count(*) FROM pg_stat_replication WHERE state IS NULL)`

// pgReplicationVerdict saf karar: sorgu sonucundan ileti ve durum üretir.
func pgReplicationVerdict(c PostgresConfig, inRecovery bool, lag *float64, streaming, hidden int) (string, bool) {
	if c.ReplicaMaxLagSec > 0 {
		if !inRecovery {
			return "Sunucu birincil (replika bekleniyordu)", false
		}
		if lag == nil {
			return "Replika gecikmesi ölçülemedi (henüz işlem oynatılmadı)", false
		}
		sec := int(*lag + 0.5)
		if sec < 0 {
			sec = 0
		}
		if sec > c.ReplicaMaxLagSec {
			return fmt.Sprintf("Replika gecikmesi %d sn (sınır %d sn)", sec, c.ReplicaMaxLagSec), false
		}
		return fmt.Sprintf("replika gecikmesi %d sn", sec), true
	}
	if inRecovery {
		return "Sunucu replika (birincil bekleniyordu)", false
	}
	if streaming < c.PrimaryMinReplicas {
		if hidden > 0 {
			return fmt.Sprintf("Akıştaki replika %d (en az %d); %d bağlantının durumu görünmüyor, kullanıcıya pg_monitor yetkisi verin", streaming, c.PrimaryMinReplicas, hidden), false
		}
		return fmt.Sprintf("Akıştaki replika %d (en az %d)", streaming, c.PrimaryMinReplicas), false
	}
	return fmt.Sprintf("akıştaki replika %d", streaming), true
}

func pgReplication(ctx context.Context, db *sql.DB, c PostgresConfig) (string, bool) {
	var inRec bool
	var lag sql.NullFloat64
	var streaming, hidden int
	if err := db.QueryRowContext(ctx, pgReplicationSQL).Scan(&inRec, &lag, &streaming, &hidden); err != nil {
		return "Replikasyon durumu okunamadı: " + describeErr(ctx, err), false
	}
	var lp *float64
	if lag.Valid {
		lp = &lag.Float64
	}
	return pgReplicationVerdict(c, inRec, lp, streaming, hidden)
}

// postgresDSN şifreyi güvenli biçimde kodlayan bir bağlantı URL'si üretir.
func postgresDSN(ctx context.Context, c PostgresConfig) string {
	u := &url.URL{Scheme: "postgres", Host: net.JoinHostPort(c.Host, strconv.Itoa(c.Port)), Path: "/" + c.Database}
	if c.Username != "" {
		if c.Password != "" {
			u.User = url.UserPassword(c.Username, c.Password)
		} else {
			u.User = url.User(c.Username)
		}
	}
	q := url.Values{}
	q.Set("sslmode", c.SSLMode)
	if secs := int(remainingTimeout(ctx).Seconds()); secs > 0 {
		q.Set("connect_timeout", strconv.Itoa(secs))
	}
	u.RawQuery = q.Encode()
	return u.String()
}
