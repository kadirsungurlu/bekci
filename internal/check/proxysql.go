package check

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/go-sql-driver/mysql"
	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// ProxySQL izleyicisi (ÜRÜN-220): yönetim arayüzüne (MySQL protokolü,
// varsayılan 6032) bağlanıp stats_mysql_connection_pool okunur. Arka uç
// durumu ONLINE dışında olan (SHUNNED, OFFLINE_HARD; isteğe bağlı
// OFFLINE_SOFT) sunucu sayısı sınırı aşarsa ya da kapsamdaki bir hostgroup'ta
// hiç ONLINE arka uç kalmazsa çalışmıyor sayılır. admin kullanıcısı yalnız
// yerelden bağlanabilir; varsayılan kimlikler (admin:admin, stats:stats)
// uzaktan reddedilir (1040). Uzaktan denetim için admin-stats_credentials'a
// salt okunur yeni bir kullanıcı eklenir.

const proxysqlLocalOnly = "ProxySQL bu kullanıcıyı yalnız yerelden kabul ediyor (varsayılan admin:admin ve stats:stats): admin-stats_credentials'a yeni kullanıcı ekleyin (SET admin-stats_credentials='stats:stats;bekci:<parola>'; LOAD ADMIN VARIABLES TO RUNTIME; SAVE ADMIN VARIABLES TO DISK)"

type ProxySQLConfig struct {
	Host             string `json:"host"`
	Port             int    `json:"port"`
	Username         string `json:"username"`
	Password         string `json:"password"` // gizli
	Hostgroups       string `json:"hostgroups,omitempty"` // virgülle ayrılmış hostgroup numaraları
	MaxUnhealthy     int    `json:"max_unhealthy,omitempty"`
	CountOfflineSoft bool   `json:"count_offline_soft,omitempty"`
}

type proxysqlChecker struct{}

func init() { Register("proxysql", proxysqlChecker{}) }

func (proxysqlChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ProxySQLConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 6032
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		return nil, invalid("ProxySQL yönetim kullanıcısı gerekli (ör. stats)")
	}
	list := caddyList(c.Hostgroups)
	if len(list) > 50 {
		return nil, invalid("En çok 50 hostgroup girilebilir")
	}
	for _, h := range list {
		if n, err := strconv.Atoi(h); err != nil || n < 0 {
			return nil, invalid("Geçersiz hostgroup numarası: %s", h)
		}
	}
	c.Hostgroups = strings.Join(list, ",")
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 1000 {
		return nil, invalid("Sağlıksız arka uç sınırı 0-1000 arasında olmalı")
	}
	return encode(c), nil
}

func (proxysqlChecker) Target(raw json.RawMessage) string {
	var c ProxySQLConfig
	json.Unmarshal(raw, &c)
	return sqlTarget(c.Username, c.Host, c.Port, "")
}

type proxysqlBackend struct {
	HG     int
	Host   string
	Port   int
	Status string
}

func (proxysqlChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c ProxySQLConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	dg := newDiag("proxysql", raw, sqlTarget(c.Username, c.Host, c.Port, "")).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	cfg := mysql.NewConfig()
	cfg.Net = "tcp"
	cfg.Addr = net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	cfg.User = c.Username
	cfg.Passwd = c.Password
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

	start := time.Now()
	if err := db.PingContext(ctx); err != nil {
		dg.failConn(ctx, err)
		var me *mysql.MySQLError
		if errors.As(err, &me) && me.Number == 1040 && strings.Contains(me.Message, "only connect locally") {
			return down(proxysqlLocalOnly)
		}
		if errors.As(err, &me) && me.Number == 1045 {
			return down("ProxySQL girişi reddedildi (1045): kullanıcı adı ve parolayı denetleyin (admin-stats_credentials ya da admin-admin_credentials)")
		}
		return down(describeErr(ctx, err))
	}
	rows, err := db.QueryContext(ctx, "SELECT hostgroup, srv_host, srv_port, status FROM stats_mysql_connection_pool")
	if err != nil {
		dg.failClass(PhaseResponse, ClassMismatch)
		return down("ProxySQL bağlantı havuzu okunamadı (yönetim portu mu? varsayılan 6032): " + describeErr(ctx, err))
	}
	defer rows.Close()
	var bs []proxysqlBackend
	for rows.Next() {
		var b proxysqlBackend
		if err := rows.Scan(&b.HG, &b.Host, &b.Port, &b.Status); err != nil {
			return down("ProxySQL bağlantı havuzu okunamadı: " + err.Error())
		}
		bs = append(bs, b)
	}
	if err := rows.Err(); err != nil {
		return down("ProxySQL bağlantı havuzu okunamadı: " + describeErr(ctx, err))
	}
	msg, ok := proxysqlVerdict(c, bs)
	if !ok {
		dg.failClass(PhaseResponse, ClassMismatch)
		return down(msg)
	}
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg}
}

// proxysqlVerdict arka uç listesinden kararı verir.
func proxysqlVerdict(c ProxySQLConfig, bs []proxysqlBackend) (string, bool) {
	want := map[int]bool{}
	for _, h := range caddyList(c.Hostgroups) {
		n, _ := strconv.Atoi(h)
		want[n] = true
	}
	online := map[int]int{}
	seen := map[int]bool{}
	var bad []string
	total, on := 0, 0
	for _, b := range bs {
		if len(want) > 0 && !want[b.HG] {
			continue
		}
		seen[b.HG] = true
		total++
		st := strings.ToUpper(strings.TrimSpace(b.Status))
		switch {
		case st == "ONLINE":
			online[b.HG]++
			on++
		case st == "OFFLINE_SOFT" && !c.CountOfflineSoft:
		default:
			bad = append(bad, fmt.Sprintf("hg%d %s %s", b.HG, net.JoinHostPort(b.Host, strconv.Itoa(b.Port)), st))
		}
	}
	var missing []string
	for h := range want {
		if !seen[h] {
			missing = append(missing, strconv.Itoa(h))
		}
	}
	if len(missing) > 0 {
		sort.Strings(missing)
		return fmt.Sprintf("ProxySQL hostgroup bulunamadı: %s", strings.Join(missing, ", ")), false
	}
	if total == 0 {
		return "ProxySQL'de tanımlı arka uç yok (mysql_servers boş ya da LOAD MYSQL SERVERS TO RUNTIME yapılmadı)", false
	}
	var empty []int
	for h := range seen {
		if online[h] == 0 {
			empty = append(empty, h)
		}
	}
	sort.Ints(empty)
	if len(empty) > 0 {
		hs := make([]string, len(empty))
		for i, h := range empty {
			hs[i] = strconv.Itoa(h)
		}
		if len(bad) == 0 {
			return fmt.Sprintf("ProxySQL hostgroup'ta ONLINE arka uç yok: %s", strings.Join(hs, ", ")), false
		}
		return fmt.Sprintf("ProxySQL hostgroup'ta ONLINE arka uç yok: %s (%s)", strings.Join(hs, ", "), proxysqlShort(bad)), false
	}
	if len(bad) > c.MaxUnhealthy {
		return fmt.Sprintf("ProxySQL sağlıksız arka uç sayısı %d (sınır %d): %s", len(bad), c.MaxUnhealthy, proxysqlShort(bad)), false
	}
	return fmt.Sprintf("ProxySQL sağlıklı: %d/%d arka uç ONLINE, %d hostgroup", on, total, len(seen)), true
}

func proxysqlShort(bad []string) string {
	if len(bad) > 5 {
		return strings.Join(bad[:5], ", ") + fmt.Sprintf(" +%d", len(bad)-5)
	}
	return strings.Join(bad, ", ")
}
