package check

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
)

// MySQLConfig MySQL/MariaDB kontrol ayarları.
type MySQLConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Username string `json:"username"`
	Password string `json:"password"` // gizli
	Database string `json:"database"` // boşsa varsayılan şema kullanılır
	Query    string `json:"query"`    // boşsa "SELECT 1"
	Expected string `json:"expected"` // boş değilse ilk satırın ilk sütunu bunu eşleşmeli
	TLS      string `json:"tls"`      // false | true | skip-verify
	// ReplicaCheck: sunucu replika olmalı, IO ve SQL iş parçacıkları
	// çalışmalı (ÜRÜN-137). ReplicaMaxLagSec > 0 da bunu açar.
	ReplicaCheck bool `json:"replica_check,omitempty"`
	// ReplicaMaxLagSec > 0: Seconds_Behind_Source bu kadar saniyeyi aşarsa
	// ya da NULL ise DOWN.
	ReplicaMaxLagSec int `json:"replica_max_lag_sec,omitempty"`
	// GaleraCheck: Galera düğümü birincil bileşende, hazır ve Synced
	// olmalı (ÜRÜN-180). GaleraMinSize > 0 da bunu açar.
	GaleraCheck bool `json:"galera_check,omitempty"`
	// GaleraMinSize > 0: wsrep_cluster_size bundan küçükse DOWN.
	GaleraMinSize int `json:"galera_min_size,omitempty"`
}

var mysqlTLSModes = map[string]bool{"false": true, "true": true, "skip-verify": true}

type mysqlChecker struct{}

func init() { Register("mysql", mysqlChecker{}) }

func (mysqlChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MySQLConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 3306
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
	c.TLS = strings.ToLower(strings.TrimSpace(c.TLS))
	if c.TLS == "" {
		c.TLS = "false"
	}
	if !mysqlTLSModes[c.TLS] {
		return nil, invalid("Geçersiz TLS modu: %s (false, true, skip-verify)", c.TLS)
	}
	if c.ReplicaMaxLagSec < 0 || c.ReplicaMaxLagSec > 86400 {
		return nil, invalid("Replika gecikme sınırı 0-86400 sn arasında olmalı")
	}
	if c.ReplicaMaxLagSec > 0 {
		c.ReplicaCheck = true
	}
	if c.GaleraMinSize < 0 || c.GaleraMinSize > 100 {
		return nil, invalid("Galera küme boyutu alt sınırı 0-100 arasında olmalı")
	}
	if c.GaleraMinSize > 0 {
		c.GaleraCheck = true
	}
	return encode(c), nil
}

func (mysqlChecker) Target(raw json.RawMessage) string {
	var c MySQLConfig
	json.Unmarshal(raw, &c)
	return sqlTarget(c.Username, c.Host, c.Port, c.Database)
}

func (mysqlChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c MySQLConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	dg := newDiag("mysql", raw, sqlTarget(c.Username, c.Host, c.Port, c.Database)).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	cfg.User = c.Username
	cfg.Passwd = c.Password
	cfg.DBName = c.Database
	cfg.TLSConfig = c.TLS
	cfg.Timeout = remainingTimeout(ctx)
	cfg.DialFunc = netguard.DialContext

	conn, err := mysql.NewConnector(cfg)
	if err != nil {
		dg.fail(ctx, PhaseConfig, err)
		return down("Bağlantı ayarı geçersiz: " + err.Error())
	}
	db := sql.OpenDB(conn)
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
	if c.ReplicaCheck || c.ReplicaMaxLagSec > 0 {
		msg, ok := mysqlReplication(ctx, db, c)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
		res.Message += "; " + msg
	}
	if c.GaleraCheck || c.GaleraMinSize > 0 {
		msg, ok := mysqlGalera(ctx, db, c)
		if !ok {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(msg)
		}
		res.Message += "; " + msg
	}
	return res
}

// mysqlGaleraVerdict saf karar: SHOW GLOBAL STATUS LIKE 'wsrep_%'
// değerleri (anahtarlar küçük harf) üzerinden (ÜRÜN-180).
func mysqlGaleraVerdict(c MySQLConfig, st map[string]string) (string, bool) {
	ready, ok := st["wsrep_ready"]
	// Galera'sız MariaDB de wsrep_* değişkenlerini gösterir; sağlayıcı
	// adı boşsa wsrep kapalıdır.
	if pn, has := st["wsrep_provider_name"]; !ok || len(st) == 0 || (has && strings.TrimSpace(pn) == "") {
		return "Sunucu Galera kümesinde değil (wsrep durumu yok)", false
	}
	if cs := st["wsrep_cluster_status"]; !strings.EqualFold(cs, "Primary") {
		if cs == "" {
			cs = "?"
		}
		return fmt.Sprintf("Galera düğümü birincil bileşende değil (%s)", cs), false
	}
	if !strings.EqualFold(ready, "ON") {
		return fmt.Sprintf("Galera düğümü hazır değil (wsrep_ready %s)", ready), false
	}
	if ls := st["wsrep_local_state_comment"]; !strings.EqualFold(ls, "Synced") {
		if ls == "" {
			ls = "?"
		}
		return fmt.Sprintf("Galera düğümü eşitlenmemiş (%s)", ls), false
	}
	size, err := strconv.Atoi(strings.TrimSpace(st["wsrep_cluster_size"]))
	if err != nil {
		return "Galera küme boyutu okunamadı", false
	}
	if c.GaleraMinSize > 0 && size < c.GaleraMinSize {
		return fmt.Sprintf("Galera küme boyutu %d (en az %d)", size, c.GaleraMinSize), false
	}
	return fmt.Sprintf("Galera eşitlenmiş, küme boyutu %d", size), true
}

func mysqlGalera(ctx context.Context, db *sql.DB, c MySQLConfig) (string, bool) {
	rows, err := db.QueryContext(ctx, "SHOW GLOBAL STATUS LIKE 'wsrep\\_%'")
	if err != nil {
		return "Galera durumu okunamadı: " + describeErr(ctx, err), false
	}
	defer rows.Close()
	st := map[string]string{}
	for rows.Next() {
		var k string
		var v sql.NullString
		if err := rows.Scan(&k, &v); err != nil {
			return "Galera durumu okunamadı: " + describeErr(ctx, err), false
		}
		st[strings.ToLower(k)] = v.String
	}
	if err := rows.Err(); err != nil {
		return "Galera durumu okunamadı: " + describeErr(ctx, err), false
	}
	return mysqlGaleraVerdict(c, st)
}

// mysqlReplica SHOW REPLICA/SLAVE STATUS satırının gereken alanları.
type mysqlReplica struct {
	Channel  string
	IO, SQL  string
	Lag      *int64 // NULL = bilinmiyor
	IOError  string
	SQLError string
}

// mysqlReplicaRows sütun adlarını eski (Slave/Master) ve yeni
// (Replica/Source) adlarıyla eşleyerek satırları okur.
func mysqlReplicaRows(rows *sql.Rows) ([]mysqlReplica, error) {
	cols, err := rows.Columns()
	if err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, c := range cols {
		k := strings.ToLower(c)
		k = strings.ReplaceAll(k, "slave", "replica")
		k = strings.ReplaceAll(k, "master", "source")
		idx[k] = i
	}
	get := func(vals []sql.RawBytes, k string) (string, bool) {
		i, ok := idx[k]
		if !ok || vals[i] == nil {
			return "", false
		}
		return string(vals[i]), true
	}
	var out []mysqlReplica
	for rows.Next() {
		vals := make([]sql.RawBytes, len(cols))
		ptrs := make([]any, len(cols))
		for i := range vals {
			ptrs[i] = &vals[i]
		}
		if err := rows.Scan(ptrs...); err != nil {
			return nil, err
		}
		var r mysqlReplica
		r.Channel, _ = get(vals, "channel_name")
		if r.Channel == "" {
			r.Channel, _ = get(vals, "connection_name") // MariaDB
		}
		r.IO, _ = get(vals, "replica_io_running")
		r.SQL, _ = get(vals, "replica_sql_running")
		r.IOError, _ = get(vals, "last_io_error")
		r.SQLError, _ = get(vals, "last_sql_error")
		if v, ok := get(vals, "seconds_behind_source"); ok {
			if n, err := strconv.ParseInt(strings.TrimSpace(v), 10, 64); err == nil {
				r.Lag = &n
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// mysqlReplicaVerdict saf karar: her kanal değerlendirilir, ilk sorun döner.
func mysqlReplicaVerdict(c MySQLConfig, rs []mysqlReplica) (string, bool) {
	if len(rs) == 0 {
		return "Sunucu replika değil (SHOW REPLICA STATUS boş)", false
	}
	var worst int64 = -1
	for _, r := range rs {
		pre := ""
		if len(rs) > 1 && r.Channel != "" {
			pre = r.Channel + ": "
		}
		if !strings.EqualFold(r.IO, "Yes") {
			if e := strings.TrimSpace(r.IOError); e != "" {
				return pre + fmt.Sprintf("Replika IO iş parçacığı çalışmıyor (%s): %s", r.IO, truncate(e, 300)), false
			}
			return pre + fmt.Sprintf("Replika IO iş parçacığı çalışmıyor (%s)", r.IO), false
		}
		if !strings.EqualFold(r.SQL, "Yes") {
			if e := strings.TrimSpace(r.SQLError); e != "" {
				return pre + fmt.Sprintf("Replika SQL iş parçacığı çalışmıyor (%s): %s", r.SQL, truncate(e, 300)), false
			}
			return pre + fmt.Sprintf("Replika SQL iş parçacığı çalışmıyor (%s)", r.SQL), false
		}
		if r.Lag == nil {
			if c.ReplicaMaxLagSec > 0 {
				return pre + "Replika gecikmesi bilinmiyor (Seconds_Behind_Source NULL)", false
			}
			continue
		}
		if c.ReplicaMaxLagSec > 0 && *r.Lag > int64(c.ReplicaMaxLagSec) {
			return pre + fmt.Sprintf("Replika gecikmesi %d sn (sınır %d sn)", *r.Lag, c.ReplicaMaxLagSec), false
		}
		if *r.Lag > worst {
			worst = *r.Lag
		}
	}
	if worst < 0 {
		return "replika çalışıyor", true
	}
	return fmt.Sprintf("replika gecikmesi %d sn", worst), true
}

func mysqlReplication(ctx context.Context, db *sql.DB, c MySQLConfig) (string, bool) {
	rows, err := db.QueryContext(ctx, "SHOW REPLICA STATUS")
	var me *mysql.MySQLError
	if err != nil && errors.As(err, &me) && me.Number == 1064 {
		// MySQL < 8.0.22 ve MariaDB < 10.5.1 yeni sözdizimini bilmez.
		rows, err = db.QueryContext(ctx, "SHOW SLAVE STATUS")
	}
	if err != nil {
		if errors.As(err, &me) && (me.Number == 1227 || me.Number == 1142) {
			return "Replikasyon durumu okunamadı: kullanıcıya REPLICATION CLIENT (MariaDB: REPLICA MONITOR) yetkisi verin", false
		}
		return "Replikasyon durumu okunamadı: " + describeErr(ctx, err), false
	}
	defer rows.Close()
	rs, err := mysqlReplicaRows(rows)
	if err != nil {
		return "Replikasyon durumu okunamadı: " + describeErr(ctx, err), false
	}
	return mysqlReplicaVerdict(c, rs)
}
