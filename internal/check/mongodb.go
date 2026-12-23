package check

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/kadirsungurlu/bekci/internal/netguard"
	"net"
	"net/url"
	"strings"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
	"go.mongodb.org/mongo-driver/v2/mongo/readpref"
)

// MongoDBConfig MongoDB kontrol ayarları. Bağlantı URI'si kullanıcı adı ve
// şifreyi içerebileceğinden gizli alan olarak saklanır.
type MongoDBConfig struct {
	URI      string `json:"uri"`      // gizli; mongodb:// veya mongodb+srv://
	Database string `json:"database"` // boşsa "admin" üzerinde ping çalıştırılır
	// Replika seti (ÜRÜN-154). Role: "" (bakılmaz), primary, secondary;
	// hello ile bağlanılan sunucunun rolü karşılaştırılır.
	Role string `json:"role,omitempty"`
	// ReplsetCheck: replSetGetStatus ile sağlıksız üye sayısı MaxUnhealthy'yi
	// aşarsa down. MaxLagSec > 0 da bunu açar.
	ReplsetCheck bool `json:"replset_check,omitempty"`
	MaxUnhealthy int  `json:"max_unhealthy,omitempty"`
	// MaxLagSec > 0: birincil optimeDate ile en geri ikincil arası saniye.
	MaxLagSec int `json:"max_lag_sec,omitempty"`
}

type mongodbChecker struct{}

func init() { Register("mongodb", mongodbChecker{}) }

func (mongodbChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MongoDBConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URI = strings.TrimSpace(c.URI)
	if c.URI == "" {
		return nil, invalid("Bağlantı URI'si gerekli")
	}
	if !strings.HasPrefix(c.URI, "mongodb://") && !strings.HasPrefix(c.URI, "mongodb+srv://") {
		return nil, invalid("URI mongodb:// veya mongodb+srv:// ile başlamalı")
	}
	c.Database = strings.TrimSpace(c.Database)
	if c.Role != "" && c.Role != "primary" && c.Role != "secondary" {
		return nil, invalid("Rol primary ya da secondary olmalı")
	}
	if c.MaxUnhealthy < 0 || c.MaxUnhealthy > 50 {
		return nil, invalid("Sağlıksız üye sınırı 0-50 arasında olmalı")
	}
	if c.MaxLagSec < 0 || c.MaxLagSec > 86400 {
		return nil, invalid("Replika gecikme sınırı 0-86400 sn arasında olmalı")
	}
	if c.MaxLagSec > 0 || c.MaxUnhealthy > 0 {
		c.ReplsetCheck = true
	}
	return encode(c), nil
}

func (mongodbChecker) Target(raw json.RawMessage) string {
	var c MongoDBConfig
	json.Unmarshal(raw, &c)
	return redactMongoURI(c.URI) + targetDBSuffix(c.Database)
}

func targetDBSuffix(db string) string {
	if db == "" {
		return ""
	}
	return "/" + db
}

// redactMongoURI URI'deki kullanıcı adı/şifreyi kaldırır.
func redactMongoURI(uri string) string {
	u, err := url.Parse(uri)
	if err != nil {
		return "mongodb://…" // ayrıştırılamıyorsa hiçbir şey sızdırma
	}
	u.User = nil
	return u.String()
}

// mongoFirstHost URI'deki ilk sunucu (ağ tanısı için). mongodb+srv:// adresinde
// sunucular SRV kaydından gelir: boş döner.
func mongoFirstHost(uri string) (string, int) {
	rest, ok := strings.CutPrefix(uri, "mongodb://")
	if !ok {
		return "", 0
	}
	if i := strings.IndexAny(rest, "/?"); i >= 0 {
		rest = rest[:i]
	}
	if i := strings.LastIndexByte(rest, '@'); i >= 0 {
		rest = rest[i+1:]
	}
	first, _, _ := strings.Cut(rest, ",")
	if first == "" {
		return "", 0
	}
	return hostPortOf(first, 27017)
}

func (mongodbChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c MongoDBConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	dg := newDiag("mongodb", raw, redactMongoURI(c.URI)+targetDBSuffix(c.Database))
	if host, port := mongoFirstHost(c.URI); host != "" {
		dg.network(host, port, true)
	}
	defer dg.attach(ctx, &res)

	timeout := remainingTimeout(ctx)
	opts := options.Client().ApplyURI(c.URI).SetConnectTimeout(timeout).SetServerSelectionTimeout(timeout).SetTimeout(timeout).SetDialer(netguard.Dialer(net.Dialer{}))
	client, err := mongo.Connect(opts)
	if err != nil {
		dg.fail(ctx, PhaseConfig, err)
		return down("Bağlantı ayarı geçersiz: " + describeErr(ctx, err))
	}
	defer func() {
		dctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		client.Disconnect(dctx)
	}()

	rp := readpref.Primary()
	if c.Role == "secondary" {
		// Tek sunuculu (directConnection) bağlantıda seçim zaten o sunucudur;
		// küme adresinde ikincil hedeflenir.
		rp = readpref.SecondaryPreferred()
	}
	start := time.Now()
	if err := client.Ping(ctx, rp); err != nil {
		dg.failConn(ctx, err)
		return down(mongoConnErr(ctx, err))
	}

	dbName := c.Database
	if dbName == "" {
		dbName = "admin"
	}
	cmdOpts := options.RunCmd().SetReadPreference(rp)
	if err := client.Database(dbName).RunCommand(ctx, bson.D{{Key: "ping", Value: 1}}, cmdOpts).Err(); err != nil {
		dg.fail(ctx, PhaseQuery, err)
		return down(describeErr(ctx, err))
	}
	res = Result{Up: true, PingMs: msSince(start), Message: "Ping başarılı"}
	if c.Role == "" && !c.ReplsetCheck {
		return res
	}
	admin := client.Database("admin")
	var hello mongoHello
	if c.Role != "" {
		err := admin.RunCommand(ctx, bson.D{{Key: "hello", Value: 1}}, cmdOpts).Decode(&hello)
		if err != nil {
			// 4.4.2 öncesi sunucular yalnız isMaster bilir.
			err = admin.RunCommand(ctx, bson.D{{Key: "isMaster", Value: 1}}, cmdOpts).Decode(&hello)
		}
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			return down("Rol okunamadı: " + describeErr(ctx, err))
		}
	}
	var st *mongoReplStatus
	if c.ReplsetCheck {
		var s mongoReplStatus
		if err := admin.RunCommand(ctx, bson.D{{Key: "replSetGetStatus", Value: 1}}, cmdOpts).Decode(&s); err != nil {
			dg.failClass(PhaseResponse, ClassMismatch)
			return down(mongoReplErr(ctx, err))
		}
		st = &s
	}
	msg, ok := mongoReplVerdict(c, hello, st)
	if !ok {
		dg.failClass(PhaseResponse, ClassMismatch)
		return down(msg)
	}
	res.Message += "; " + msg
	return res
}

// mongoConnErr yanlış parolayı ayrı iletiyle bildirir; sürücü bunu uzun
// İngilizce el sıkışma metnine gömer.
func mongoConnErr(ctx context.Context, err error) string {
	var ce mongo.CommandError
	if (errors.As(err, &ce) && ce.Code == 18) || strings.Contains(err.Error(), "(AuthenticationFailed)") {
		return "Kimlik doğrulama başarısız (kullanıcı adı ya da parola)"
	}
	// Sürücü reddedilen bağlantıyı süre dolana dek yeniden dener; asıl sebep
	// topoloji özetinde kalır. Kümenin bir üyesi bile yanıt verdiyse
	// (Type: RS...) sebep o değildir.
	if s := err.Error(); strings.Contains(s, "connection refused") && !strings.Contains(s, "Type: RS") {
		return "Bağlantı reddedildi"
	}
	return describeErr(ctx, err)
}

// mongoHello hello / isMaster yanıtının gereken alanları.
type mongoHello struct {
	SetName           string `bson:"setName"`
	IsWritablePrimary bool   `bson:"isWritablePrimary"`
	IsMaster          bool   `bson:"ismaster"`
	Secondary         bool   `bson:"secondary"`
}

func (h mongoHello) role() string {
	switch {
	case h.IsWritablePrimary || h.IsMaster:
		return "primary"
	case h.Secondary:
		return "secondary"
	}
	return "other"
}

// mongoReplStatus replSetGetStatus yanıtının gereken alanları.
type mongoReplStatus struct {
	Set     string            `bson:"set"`
	Members []mongoReplMember `bson:"members"`
}

type mongoReplMember struct {
	Name       string    `bson:"name"`
	Health     float64   `bson:"health"`
	State      int       `bson:"state"`
	StateStr   string    `bson:"stateStr"`
	OptimeDate time.Time `bson:"optimeDate"`
}

// mongoReplErr replSetGetStatus hatasını açıklar: replika seti değil ya da
// yetki yok (clusterMonitor ipucu).
func mongoReplErr(ctx context.Context, err error) string {
	var ce mongo.CommandError
	if errors.As(err, &ce) {
		switch ce.Code {
		case 76, 94: // NoReplicationEnabled, NotYetInitialized
			return "Sunucu replika setinde değil"
		case 13: // Unauthorized
			return "Replika seti durumu okunamadı: kullanıcıya clusterMonitor rolü verin"
		}
	}
	return "Replika seti durumu okunamadı: " + describeErr(ctx, err)
}

// mongoReplVerdict saf karar: rol, sağlıksız üye sayısı, gecikme.
func mongoReplVerdict(c MongoDBConfig, h mongoHello, st *mongoReplStatus) (string, bool) {
	var parts []string
	if c.Role != "" {
		if h.SetName == "" {
			return "Sunucu replika setinde değil", false
		}
		r := h.role()
		if r != c.Role {
			return fmt.Sprintf("MongoDB rolü %s (beklenen: %s)", r, c.Role), false
		}
		parts = append(parts, r)
	}
	if st == nil {
		return strings.Join(parts, "; "), true
	}
	var bad []string
	var primary *mongoReplMember
	for i := range st.Members {
		m := &st.Members[i]
		switch {
		case m.Health != 1 || (m.State != 1 && m.State != 2 && m.State != 7):
			bad = append(bad, m.Name+" "+m.StateStr)
		case m.State == 1:
			primary = m
		}
	}
	if len(bad) > c.MaxUnhealthy {
		return fmt.Sprintf("Sağlıksız üye %d (en çok %d): %s", len(bad), c.MaxUnhealthy, strings.Join(bad, ", ")), false
	}
	if primary == nil {
		return "Replika setinde birincil yok", false
	}
	summary := fmt.Sprintf("%d üye, %d sağlıksız", len(st.Members), len(bad))
	if c.MaxLagSec > 0 {
		lag := 0
		worst := ""
		for _, m := range st.Members {
			if m.State != 2 || m.Health != 1 {
				continue
			}
			if d := int(primary.OptimeDate.Sub(m.OptimeDate).Seconds()); d > lag {
				lag, worst = d, m.Name
			}
		}
		if lag > c.MaxLagSec {
			return fmt.Sprintf("Replika gecikmesi %d sn (%s, sınır %d sn)", lag, worst, c.MaxLagSec), false
		}
		summary = fmt.Sprintf("%d üye, %d sağlıksız, gecikme %d sn", len(st.Members), len(bad), lag)
	}
	parts = append(parts, summary)
	return strings.Join(parts, "; "), true
}
