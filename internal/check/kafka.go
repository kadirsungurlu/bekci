package check

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// Kafka izleyicisi: dış kütüphane olmadan Kafka tel protokolüyle
//  1. önyükleme listesindeki ilk erişilen broker'a bağlanır (isteğe bağlı TLS),
//  2. ApiVersions ile desteklenen sürümleri öğrenir,
//  3. isteğe bağlı SASL/PLAIN ya da SCRAM-SHA-256/512 kimlik doğrulaması yapar,
//  4. Metadata ile kümedeki broker sayısını alır (denetleyici kimliği iletiye
//     yazılmaz: KRaft kümesi istemciye her seferinde rastgele broker verir); konu
//     verilirse konunun varlığına ve liderli bölümlerine bakar.
// Lidersiz bölüm çalışmıyor sayılır; eksik eşlemeli (ISR < kopya) bölüm
// iletide belirtilir ama izleyiciyi düşürmez.

type KafkaConfig struct {
	Brokers   string `json:"brokers"` // "host:port, host:port" (en çok 10)
	Topic     string `json:"topic"`   // boşsa yalnız küme
	TLS       bool   `json:"tls"`
	IgnoreTLS bool   `json:"ignore_tls"`
	SASL      string `json:"sasl"` // "", "plain", "scram-sha-256", "scram-sha-512"
	Username  string `json:"username"`
	Password  string `json:"password"`
	Produce   bool   `json:"produce"` // konunun 0. bölümüne deneme iletisi yaz (acks=1)
	Group     string `json:"group"`   // tüketici grubu: konudaki toplam gecikme (lag)
	MaxLag    int64  `json:"max_lag"` // 0 = yalnız iletide; aşarsa down
}

type kafkaChecker struct{}

func init() { Register("kafka", kafkaChecker{}) }

func kafkaBrokerList(s string) []string {
	var out []string
	for _, p := range strings.FieldsFunc(s, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		if p = strings.TrimSpace(p); p != "" {
			out = append(out, p)
		}
	}
	return out
}

func (kafkaChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c KafkaConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	list := kafkaBrokerList(c.Brokers)
	if len(list) == 0 {
		return nil, invalid("En az bir broker adresi gerekli")
	}
	if len(list) > 10 {
		return nil, invalid("En çok 10 broker adresi verilebilir")
	}
	for i, b := range list {
		h, p, err := net.SplitHostPort(b)
		if err != nil {
			// port yazılmamışsa 9092
			h, p = strings.Trim(b, "[]"), "9092"
		}
		n, err := strconv.Atoi(p)
		if h == "" || err != nil || n < 1 || n > 65535 || strings.ContainsAny(h, "/@?#") {
			return nil, invalid("Broker adresi host:port biçiminde olmalı: %s", b)
		}
		list[i] = net.JoinHostPort(h, p)
	}
	c.Brokers = strings.Join(list, ", ")
	c.Topic = strings.TrimSpace(c.Topic)
	if len(c.Topic) > 249 {
		return nil, invalid("Konu adı en çok 249 karakter olabilir")
	}
	c.SASL = strings.ToLower(strings.TrimSpace(c.SASL))
	switch c.SASL {
	case "", "none":
		c.SASL, c.Username, c.Password = "", "", ""
	case "plain", "scram-sha-256", "scram-sha-512":
		c.Username = strings.TrimSpace(c.Username)
		if c.Username == "" {
			return nil, invalid("Kullanıcı adı gerekli")
		}
	default:
		return nil, invalid("Desteklenmeyen SASL yöntemi: %s", c.SASL)
	}
	if !c.TLS {
		c.IgnoreTLS = false
	}
	if c.Produce && c.Topic == "" {
		return nil, invalid("Deneme iletisi için konu gerekli")
	}
	c.Group = strings.TrimSpace(c.Group)
	if len(c.Group) > 255 {
		return nil, invalid("Tüketici grubu adı en çok 255 karakter olabilir")
	}
	if c.Group != "" && c.Topic == "" {
		return nil, invalid("Tüketici grubu gecikmesi için konu gerekli")
	}
	if c.MaxLag < 0 || c.MaxLag > 1e15 {
		return nil, invalid("Gecikme sınırı 0 ile 1000000000000000 arasında olmalı")
	}
	if c.Group == "" {
		c.MaxLag = 0
	}
	return encode(c), nil
}

func (kafkaChecker) Target(raw json.RawMessage) string {
	var c KafkaConfig
	json.Unmarshal(raw, &c)
	list := kafkaBrokerList(c.Brokers)
	t := ""
	if len(list) > 0 {
		t = list[0]
	}
	if c.Topic != "" {
		t += " / " + c.Topic
	}
	return t
}

func (kafkaChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c KafkaConfig
	json.Unmarshal(raw, &c)
	list := kafkaBrokerList(c.Brokers)
	if len(list) == 0 {
		return down("En az bir broker adresi gerekli")
	}
	start := time.Now()
	var conn net.Conn
	var err error
	used := ""
	for _, b := range list {
		if conn, err = kafkaDial(ctx, b, c); err == nil {
			used = b
			break
		}
		if ctx.Err() != nil {
			break
		}
	}
	if err != nil {
		return down(kafkaMsg(ctx, err))
	}
	defer conn.Close()
	ping := time.Since(start).Milliseconds()
	k := &kafkaConn{c: conn, r: bufio.NewReader(conn)}
	fail := func(err error) Result {
		return Result{Up: false, PingMs: ping, Message: kafkaMsg(ctx, err)}
	}

	vers, err := k.setup(c)
	if err != nil {
		return fail(err)
	}
	md, err := k.metadata(vers, c.Topic)
	if err != nil {
		return fail(err)
	}
	if c.Topic == "" {
		return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Kafka kümesi: %d broker", md.brokers)}
	}
	if md.topicErr == 3 || !md.topicFound {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Konu bulunamadı: %s", c.Topic)}
	}
	if md.topicErr == 29 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Konuya erişim yetkisi yok: %s", c.Topic)}
	}
	if md.topicErr != 0 && md.topicErr != 9 { // 9 = REPLICA_NOT_AVAILABLE, bölümlere bakılır
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Konu hatası: %s (kod %d)", c.Topic, md.topicErr)}
	}
	if md.noLeader > 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("%d/%d bölümün lideri yok (%s)", md.noLeader, md.partitions, c.Topic)}
	}
	msg := fmt.Sprintf("%d bölüm, hepsinin lideri var (%d broker)", md.partitions, md.brokers)
	if md.underRepl > 0 {
		msg = fmt.Sprintf("%d bölüm, %d bölümde eksik eşleme (%d broker)", md.partitions, md.underRepl, md.brokers)
	}
	if c.Produce {
		ms, err := kafkaProduceLeader(ctx, c, k, vers, used, md)
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Deneme iletisi yazılamadı: %s", kafkaMsg(ctx, err))}
		}
		msg = fmt.Sprintf("%s; deneme iletisi yazıldı (bölüm 0, %d ms)", msg, ms)
	}
	if c.Group == "" {
		return Result{Up: true, PingMs: ping, Message: msg}
	}
	lag, err := kafkaGroupLag(ctx, c, k, vers, used, md)
	if err != nil {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tüketici grubu gecikmesi alınamadı (%s): %s", c.Group, kafkaMsg(ctx, err))}
	}
	if lag.committed == 0 {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tüketici grubu bu konuda ofset kaydetmemiş: %s", c.Group)}
	}
	lmsg := fmt.Sprintf("%s; grup %s gecikmesi %d", msg, c.Group, lag.total)
	if lag.uncommitted > 0 {
		lmsg = fmt.Sprintf("%s (%d bölümde kayıtlı ofset yok)", lmsg, lag.uncommitted)
	}
	if c.MaxLag > 0 && lag.total > c.MaxLag {
		return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("Tüketici grubu gecikmesi %d > %d (%s, en geri bölüm %d: %d)", lag.total, c.MaxLag, c.Group, lag.worstPart, lag.worst)}
	}
	return Result{Up: true, PingMs: ping, Message: lmsg}
}

// kafkaDial broker'a bağlanır (TLS seçiliyse el sıkışır), süre sınırını koyar.
func kafkaDial(ctx context.Context, addr string, c KafkaConfig) (net.Conn, error) {
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, err
	}
	if c.TLS {
		host, _, _ := net.SplitHostPort(addr)
		tc := tls.Client(conn, &tls.Config{ServerName: host, InsecureSkipVerify: c.IgnoreTLS})
		if err := tc.HandshakeContext(ctx); err != nil {
			conn.Close()
			return nil, err
		}
		conn = tc
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	return conn, nil
}

// setup ApiVersions + isteğe bağlı SASL.
func (k *kafkaConn) setup(c KafkaConfig) (kafkaVersions, error) {
	vers, err := k.apiVersions()
	if err != nil {
		return nil, err
	}
	if c.SASL != "" {
		if err := k.sasl(vers, c.SASL, c.Username, c.Password); err != nil {
			return nil, err
		}
	}
	return vers, nil
}

func kafkaMsg(ctx context.Context, err error) string {
	var ke kafkaErr
	if errors.As(err, &ke) {
		return ke.msg
	}
	if errors.Is(err, errKafkaProto) {
		return "Yanıt Kafka protokolüne uymuyor"
	}
	// Broker, beklemediği TLS/SASL biçimini görünce yanıt vermeden kapatır.
	if errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return "Broker bağlantıyı yanıt vermeden kapattı (TLS ve SASL ayarını denetleyin)"
	}
	return describeErr(ctx, err)
}

// kafkaProduceLeader 0. bölümün liderine (bağlı broker'ın adresiyse aynı
// bağlantıdan, değilse yeni bağlantı + SASL ile) deneme iletisi yazar.
func kafkaProduceLeader(ctx context.Context, c KafkaConfig, k *kafkaConn, vers kafkaVersions, used string, md kafkaMeta) (int64, error) {
	addr, ok := md.addrs[md.leader0]
	if !ok {
		return 0, kafkaErr{"Bölüm 0'ın lideri bulunamadı"}
	}
	start := time.Now()
	if addr != used {
		conn, err := kafkaDial(ctx, addr, c)
		if err != nil {
			return 0, kafkaErr{fmt.Sprintf("Bölüm 0 liderine (%s) bağlanılamadı: %s", addr, describeErr(ctx, err))}
		}
		defer conn.Close()
		k = &kafkaConn{c: conn, r: bufio.NewReader(conn)}
		if vers, err = k.setup(c); err != nil {
			return 0, err
		}
	}
	if err := k.produce(vers, c.Topic, time.Now()); err != nil {
		return 0, err
	}
	return time.Since(start).Milliseconds(), nil
}

// ---- tel protokolü (yalnız esnek olmayan sürümler) ----

var errKafkaProto = errors.New("kafka protocol")

type kafkaErr struct{ msg string }

func (e kafkaErr) Error() string { return e.msg }

type kafkaConn struct {
	c    net.Conn
	r    *bufio.Reader
	corr int32
}

type kafkaVersions map[int16][2]int16

// pick istemcinin bildiği [lo,hi] aralığında broker'ın desteklediği en yüksek
// sürümü döner; yoksa -1.
func (v kafkaVersions) pick(key, lo, hi int16) int16 {
	r, ok := v[key]
	if !ok {
		return -1
	}
	if r[1] < hi {
		hi = r[1]
	}
	if r[0] > lo {
		lo = r[0]
	}
	if hi < lo {
		return -1
	}
	return hi
}

type kafkaBuf struct{ b []byte }

func (w *kafkaBuf) i16(v int16) { w.b = binary.BigEndian.AppendUint16(w.b, uint16(v)) }
func (w *kafkaBuf) i32(v int32) { w.b = binary.BigEndian.AppendUint32(w.b, uint32(v)) }
func (w *kafkaBuf) str(s string) {
	w.i16(int16(len(s)))
	w.b = append(w.b, s...)
}
func (w *kafkaBuf) bytes(p []byte) {
	w.i32(int32(len(p)))
	w.b = append(w.b, p...)
}

func (k *kafkaConn) roundTrip(key, ver int16, body []byte) (*kafkaRd, error) {
	k.corr++
	h := kafkaBuf{}
	h.i32(0)
	h.i16(key)
	h.i16(ver)
	h.i32(k.corr)
	h.str("bekci")
	h.b = append(h.b, body...)
	binary.BigEndian.PutUint32(h.b, uint32(len(h.b)-4))
	if _, err := k.c.Write(h.b); err != nil {
		return nil, err
	}
	var hdr [8]byte
	if _, err := io.ReadFull(k.r, hdr[:]); err != nil {
		return nil, err
	}
	n := int32(binary.BigEndian.Uint32(hdr[:4]))
	if n < 4 || n > 16<<20 || int32(binary.BigEndian.Uint32(hdr[4:])) != k.corr {
		return nil, errKafkaProto
	}
	p := make([]byte, n-4)
	if _, err := io.ReadFull(k.r, p); err != nil {
		return nil, err
	}
	return &kafkaRd{b: p}, nil
}

type kafkaRd struct {
	b   []byte
	bad bool
}

func (r *kafkaRd) take(n int) []byte {
	if r.bad || n < 0 || len(r.b) < n {
		r.bad = true
		return make([]byte, max(n, 0))
	}
	p := r.b[:n]
	r.b = r.b[n:]
	return p
}
func (r *kafkaRd) i16() int16 { return int16(binary.BigEndian.Uint16(r.take(2))) }
func (r *kafkaRd) i32() int32 { return int32(binary.BigEndian.Uint32(r.take(4))) }
func (r *kafkaRd) str() string {
	n := r.i16()
	if n < 0 {
		return ""
	}
	return string(r.take(int(n)))
}
func (r *kafkaRd) arr() int {
	n := r.i32()
	if n < 0 {
		return 0
	}
	if int(n) > len(r.b) { // her öğe en az 1 bayt
		r.bad = true
		return 0
	}
	return int(n)
}

func (k *kafkaConn) apiVersions() (kafkaVersions, error) {
	r, err := k.roundTrip(18, 0, nil)
	if err != nil {
		return nil, err
	}
	code := r.i16()
	v := kafkaVersions{}
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		key, lo, hi := r.i16(), r.i16(), r.i16()
		v[key] = [2]int16{lo, hi}
	}
	if r.bad {
		return nil, errKafkaProto
	}
	if code != 0 {
		return nil, kafkaErr{fmt.Sprintf("ApiVersions hata kodu %d", code)}
	}
	return v, nil
}

// sasl SaslHandshake ile yöntemi seçer, ardından SaslAuthenticate adımlarını
// yürütür (PLAIN tek adım, SCRAM iki adım + sunucu imzası denetimi).
func (k *kafkaConn) sasl(v kafkaVersions, mech, user, pass string) error {
	hv := v.pick(17, 1, 1)
	av := v.pick(36, 0, 1)
	if hv < 0 || av < 0 {
		return kafkaErr{"Broker SASL kimlik doğrulamasını desteklemiyor"}
	}
	name := strings.ToUpper(mech)
	w := kafkaBuf{}
	w.str(name)
	r, err := k.roundTrip(17, hv, w.b)
	if err != nil {
		return err
	}
	code := r.i16()
	var mechs []string
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		mechs = append(mechs, r.str())
	}
	if r.bad {
		return errKafkaProto
	}
	if code != 0 {
		return kafkaErr{fmt.Sprintf("Broker %s yöntemini kabul etmiyor (desteklenen: %s)", name, strings.Join(mechs, ", "))}
	}
	step := func(p []byte) ([]byte, error) { return k.saslAuth(av, p) }
	if mech == "plain" {
		_, err := step([]byte("\x00" + user + "\x00" + pass))
		return err
	}
	return scramLogin(step, mech, user, pass, "")
}

// saslAuth tek SaslAuthenticate isteği; sunucunun auth_bytes yanıtını döndürür.
func (k *kafkaConn) saslAuth(av int16, payload []byte) ([]byte, error) {
	w := kafkaBuf{}
	w.bytes(payload)
	r, err := k.roundTrip(36, av, w.b)
	if err != nil {
		return nil, err
	}
	code := r.i16()
	r.str() // error_message
	n := r.i32()
	var out []byte
	if n > 0 {
		out = r.take(int(n))
	}
	if r.bad {
		return nil, errKafkaProto
	}
	if code != 0 {
		return nil, errKafkaAuth
	}
	return out, nil
}

var errKafkaAuth = kafkaErr{"Kimlik doğrulama başarısız (kullanıcı adı ya da parola)"}

type kafkaMeta struct {
	addrs                map[int32]string // node id -> host:port
	leaders              map[int32]int32  // konunun bölümü -> lider
	leader0              int32            // konunun 0. bölümünün lideri
	brokers              int
	topicFound           bool
	topicErr             int16
	partitions, noLeader int
	underRepl            int
}

func (k *kafkaConn) metadata(v kafkaVersions, topic string) (kafkaMeta, error) {
	var md kafkaMeta
	ver := v.pick(3, 1, 8) // 9+ esnek kodlama
	if ver < 0 {
		return md, kafkaErr{"Broker'ın Metadata sürümü desteklenmiyor"}
	}
	w := kafkaBuf{}
	if topic == "" {
		w.i32(0) // boş dizi: konu yok, yalnız broker'lar
	} else {
		w.i32(1)
		w.str(topic)
	}
	if ver >= 4 {
		w.b = append(w.b, 0) // allow_auto_topic_creation = false
	}
	if ver >= 8 {
		w.b = append(w.b, 0, 0) // include_*_authorized_operations = false
	}
	r, err := k.roundTrip(3, ver, w.b)
	if err != nil {
		return md, err
	}
	if ver >= 3 {
		r.i32() // throttle
	}
	md.brokers = r.arr()
	md.addrs, md.leader0, md.leaders = map[int32]string{}, -1, map[int32]int32{}
	for i := 0; i < md.brokers && !r.bad; i++ {
		id := r.i32()
		host := r.str()
		port := r.i32()
		if ver >= 1 {
			r.str() // rack (nullable)
		}
		md.addrs[id] = net.JoinHostPort(host, strconv.Itoa(int(port)))
	}
	if ver >= 2 {
		r.str() // cluster_id
	}
	r.i32() // denetleyici
	for i, n := 0, r.arr(); i < n && !r.bad; i++ {
		code := r.i16()
		name := r.str()
		r.take(1) // is_internal
		mine := name == topic
		if mine {
			md.topicFound, md.topicErr = true, code
		}
		for j, pn := 0, r.arr(); j < pn && !r.bad; j++ {
			perr := r.i16()
			idx := r.i32()
			leader := r.i32()
			if mine {
				md.leaders[idx] = leader
				if idx == 0 {
					md.leader0 = leader
				}
			}
			if ver >= 7 {
				r.i32() // leader epoch
			}
			replicas := r.arr()
			r.take(4 * replicas)
			isr := r.arr()
			r.take(4 * isr)
			if ver >= 5 {
				r.take(4 * r.arr()) // offline replicas
			}
			if mine {
				md.partitions++
				if leader < 0 || (perr != 0 && perr != 9) {
					md.noLeader++
				} else if isr < replicas {
					md.underRepl++
				}
			}
		}
		if ver >= 8 {
			r.i32() // topic authorized operations
		}
	}
	if r.bad {
		return md, errKafkaProto
	}
	return md, nil
}
