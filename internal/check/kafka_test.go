package check

import (
	"bufio"
	"context"
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/sha512"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

// sahteKafka ApiVersions, SaslHandshake, SaslAuthenticate ve Metadata
// isteklerini yanıtlayan en küçük broker. metaVer broker'ın desteklediği en
// yüksek Metadata sürümü; leaders bölüm liderleri (-1 = lider yok).
type sahteKafka struct {
	metaVer int16
	sasl    bool
	scram   string // "SCRAM-SHA-512" ise yalnız bu yöntem, parola "gizli"
	leaders []int32
	isr     int // her bölümde ISR sayısı (kopya 2)
	gotVer  int16
}

func (s *sahteKafka) serve(t *testing.T) string {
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
			go s.handle(c)
		}
	}()
	return ln.Addr().String()
}

func (s *sahteKafka) handle(c net.Conn) {
	defer c.Close()
	br := bufio.NewReader(c)
	authed := !s.sasl && s.scram == ""
	var scramFirst, scramNonce string
	for {
		var hdr [4]byte
		if _, err := io.ReadFull(br, hdr[:]); err != nil {
			return
		}
		p := make([]byte, binary.BigEndian.Uint32(hdr[:]))
		if _, err := io.ReadFull(br, p); err != nil {
			return
		}
		r := &kafkaRd{b: p}
		key, ver, corr := r.i16(), r.i16(), r.i32()
		r.str() // client id
		w := kafkaBuf{}
		w.i32(0)
		w.i32(corr)
		switch key {
		case 18:
			w.i16(0)
			w.i32(3)
			for _, k := range [][3]int16{{3, 0, s.metaVer}, {17, 0, 1}, {36, 0, 2}} {
				w.i16(k[0])
				w.i16(k[1])
				w.i16(k[2])
			}
		case 17:
			mech, want := r.str(), "PLAIN"
			if s.scram != "" {
				want = s.scram
			}
			if mech != want {
				w.i16(33)
			} else {
				w.i16(0)
			}
			w.i32(1)
			w.str(want)
		case 36:
			n := r.i32()
			b := string(r.take(int(n)))
			if s.scram != "" {
				out, ok, done := sahteScram(b, &scramFirst, &scramNonce)
				if done && ok {
					authed = true
				}
				if ok {
					w.i16(0)
				} else {
					w.i16(58)
				}
				w.i16(-1)
				w.bytes(out)
				if ver >= 1 {
					w.b = binary.BigEndian.AppendUint64(w.b, 0)
				}
				break
			}
			if b == "\x00mon\x00gizli" {
				authed = true
				w.i16(0)
			} else {
				w.i16(58)
			}
			w.i16(-1)
			w.i32(0)
			if ver >= 1 {
				w.b = binary.BigEndian.AppendUint64(w.b, 0)
			}
		case 3:
			if !authed {
				return // gerçek broker kimliksiz isteği keser
			}
			s.gotVer = ver
			var topics []string
			for i, n := 0, r.arr(); i < n; i++ {
				topics = append(topics, r.str())
			}
			if ver >= 3 {
				w.i32(0)
			}
			w.i32(2)
			for id := int32(1); id <= 2; id++ {
				w.i32(id)
				w.str("b")
				w.i32(9092)
				w.i16(-1)
			}
			if ver >= 2 {
				w.str("kume")
			}
			w.i32(1)
			w.i32(int32(len(topics)))
			for _, tp := range topics {
				if tp != "olaylar" {
					w.i16(3)
					w.str(tp)
					w.b = append(w.b, 0)
					w.i32(0)
				} else {
					w.i16(0)
					w.str(tp)
					w.b = append(w.b, 0)
					w.i32(int32(len(s.leaders)))
					for i, l := range s.leaders {
						w.i16(0)
						w.i32(int32(i))
						w.i32(l)
						if ver >= 7 {
							w.i32(0)
						}
						w.i32(2)
						w.i32(1)
						w.i32(2)
						w.i32(int32(s.isr))
						for j := 0; j < s.isr; j++ {
							w.i32(1)
						}
						if ver >= 5 {
							w.i32(0)
						}
					}
				}
				if ver >= 8 {
					w.i32(0)
				}
			}
		default:
			return
		}
		binary.BigEndian.PutUint32(w.b, uint32(len(w.b)-4))
		c.Write(w.b)
	}
}

func kafkaRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := kafkaChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return kafkaChecker{}.Check(ctx, n)
}

func TestKafka(t *testing.T) {
	for _, mv := range []int16{1, 4, 8, 12} {
		s := &sahteKafka{metaVer: mv, leaders: []int32{1, 2, 1}, isr: 2}
		addr := s.serve(t)
		r := kafkaRun(t, map[string]any{"brokers": "127.0.0.1:1, " + addr})
		if !r.Up || r.Message != "Kafka kümesi: 2 broker, denetleyici 1" {
			t.Fatalf("v%d küme: %+v", mv, r)
		}
		r = kafkaRun(t, map[string]any{"brokers": addr, "topic": "olaylar"})
		if !r.Up || r.Message != "3 bölüm, hepsinin lideri var (2 broker)" {
			t.Fatalf("v%d konu: %+v", mv, r)
		}
		want := mv
		if want > 8 {
			want = 8
		}
		if s.gotVer != want {
			t.Fatalf("Metadata sürümü %d, beklenen %d", s.gotVer, want)
		}
	}

	cases := []struct {
		name string
		s    *sahteKafka
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"lidersiz", &sahteKafka{metaVer: 5, leaders: []int32{1, -1}, isr: 2}, map[string]any{"topic": "olaylar"}, false, "1/2 bölümün lideri yok (olaylar)"},
		{"eksik eşleme", &sahteKafka{metaVer: 5, leaders: []int32{1, 2}, isr: 1}, map[string]any{"topic": "olaylar"}, true, "2 bölüm, 2 bölümde eksik eşleme (2 broker)"},
		{"konu yok", &sahteKafka{metaVer: 5}, map[string]any{"topic": "yok"}, false, "Konu bulunamadı: yok"},
		{"sasl", &sahteKafka{metaVer: 5, sasl: true}, map[string]any{"sasl": "plain", "username": "mon", "password": "gizli"}, true, "Kafka kümesi: 2 broker, denetleyici 1"},
		{"scram", &sahteKafka{metaVer: 5, scram: "SCRAM-SHA-512"}, map[string]any{"sasl": "scram-sha-512", "username": "mon", "password": "gizli"}, true, "Kafka kümesi: 2 broker, denetleyici 1"},
		{"scram yanlış", &sahteKafka{metaVer: 5, scram: "SCRAM-SHA-512"}, map[string]any{"sasl": "scram-sha-512", "username": "mon", "password": "x"}, false, "Kimlik doğrulama başarısız (kullanıcı adı ya da parola)"},
		{"scram yöntem yok", &sahteKafka{metaVer: 5, sasl: true}, map[string]any{"sasl": "scram-sha-256", "username": "mon", "password": "gizli"}, false, "Broker SCRAM-SHA-256 yöntemini kabul etmiyor (desteklenen: PLAIN)"},
		{"sasl yanlış", &sahteKafka{metaVer: 5, sasl: true}, map[string]any{"sasl": "plain", "username": "mon", "password": "x"}, false, "Kimlik doğrulama başarısız (kullanıcı adı ya da parola)"},
	}
	for _, c := range cases {
		c.cfg["brokers"] = c.s.serve(t)
		r := kafkaRun(t, c.cfg)
		if r.Up != c.up || r.Message != c.msg {
			t.Errorf("%s: %+v", c.name, r)
		}
		assertEnglish(t, r.Message)
	}

	// Kafka olmayan sunucu
	ln, _ := net.Listen("tcp", "127.0.0.1:0")
	defer ln.Close()
	go func() {
		c, err := ln.Accept()
		if err == nil {
			c.Write([]byte("HTTP/1.1 400 Bad Request\r\n\r\n"))
			c.Close()
		}
	}()
	r := kafkaRun(t, map[string]any{"brokers": ln.Addr().String()})
	if r.Up || !strings.Contains(r.Message, "Kafka") {
		t.Errorf("kafka olmayan: %+v", r)
	}
	assertEnglish(t, r.Message)
}

func TestKafkaNormalize(t *testing.T) {
	n, err := kafkaChecker{}.Normalize(json.RawMessage(`{"brokers":"k1, k2:9093\n[::1]:9094","sasl":"none","username":"x","ignore_tls":true}`))
	if err != nil {
		t.Fatal(err)
	}
	var c KafkaConfig
	json.Unmarshal(n, &c)
	if c.Brokers != "k1:9092, k2:9093, [::1]:9094" || c.Username != "" || c.IgnoreTLS {
		t.Fatalf("%+v", c)
	}
	for _, bad := range []string{`{}`, `{"brokers":"k:0"}`, `{"brokers":"k:x"}`, `{"brokers":"a","sasl":"scram"}`, `{"brokers":"a","sasl":"scram-sha-256"}`, `{"brokers":"a","sasl":"plain"}`} {
		_, err := kafkaChecker{}.Normalize(json.RawMessage(bad))
		if err == nil {
			t.Errorf("kabul edildi: %s", bad)
			continue
		}
		if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("çevrilemedi: %q", en)
		}
	}
	if got := (kafkaChecker{}).Target(n); got != "k1:9092" {
		t.Errorf("target %q", got)
	}
}

// sahteScram SCRAM-SHA-512 sunucu tarafı (kullanıcı mon, parola gizli).
// Dönüş: sunucu iletisi, başarılı mı, son adım mı.
func sahteScram(msg string, first, nonce *string) ([]byte, bool, bool) {
	salt := []byte("tuz-tuz-tuz")
	salted, _ := pbkdf2.Key(sha512.New, "gizli", salt, 4096, 64)
	mac := func(k []byte, s string) []byte { m := hmac.New(sha512.New, k); m.Write([]byte(s)); return m.Sum(nil) }
	if *first == "" {
		*first = strings.TrimPrefix(msg, "n,,")
		_, cn, _ := strings.Cut(*first, ",r=")
		*nonce = cn + "SUNUCU"
		return []byte("r=" + *nonce + ",s=" + base64.StdEncoding.EncodeToString(salt) + ",i=4096"), true, false
	}
	final, proof, _ := strings.Cut(msg, ",p=")
	sfm := "r=" + *nonce + ",s=" + base64.StdEncoding.EncodeToString(salt) + ",i=4096"
	auth := *first + "," + sfm + "," + final
	ck := mac(salted, "Client Key")
	st := sha512.Sum512(ck)
	sig := mac(st[:], auth)
	for i := range sig {
		sig[i] ^= ck[i]
	}
	if base64.StdEncoding.EncodeToString(sig) != proof {
		return nil, false, true
	}
	return []byte("v=" + base64.StdEncoding.EncodeToString(mac(mac(salted, "Server Key"), auth))), true, true
}

// TestScramRFC7677 RFC 7677 örnek konuşması (SCRAM-SHA-256).
func TestScramRFC7677(t *testing.T) {
	adim := 0
	step := func(p []byte) ([]byte, error) {
		adim++
		switch adim {
		case 1:
			if string(p) != "n,,n=user,r=rOprNGfwEbeRWgbNEkqO" {
				t.Fatalf("ilk ileti %q", p)
			}
			return []byte("r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096"), nil
		default:
			if string(p) != "c=biws,r=rOprNGfwEbeRWgbNEkqO%hvYDpWUa2RaTCAfuxFIlj)hNlF$k0,p=dHzbZapWIk4jUhN+Ute9ytag9zjfMHgsqmmiz7AndVQ=" {
				t.Fatalf("son ileti %q", p)
			}
			return []byte("v=6rriTRBi23WpRR/wtup+mMhUZUn/dB5nLTJRsjl95G4="), nil
		}
	}
	if err := scramLogin(step, "scram-sha-256", "user", "pencil", "rOprNGfwEbeRWgbNEkqO"); err != nil {
		t.Fatal(err)
	}
	// Sahte sunucu imzası reddedilmeli; kısaltılmış nonce reddedilmeli.
	adim = 0
	kotu := func(p []byte) ([]byte, error) {
		adim++
		if adim == 1 {
			return []byte("r=rOprNGfwEbeRWgbNEkqOx,s=W22ZaJ0SNY7soEsUEjb6gQ==,i=4096"), nil
		}
		return []byte("v=AAAA"), nil
	}
	if err := scramLogin(kotu, "scram-sha-256", "user", "pencil", "rOprNGfwEbeRWgbNEkqO"); err == nil || err.Error() != "Broker SCRAM imzası doğrulanamadı" {
		t.Fatalf("sahte imza: %v", err)
	}
	if err := scramLogin(func([]byte) ([]byte, error) { return []byte("r=baska,s=AA==,i=4096"), nil }, "scram-sha-256", "u", "p", "rOpr"); err == nil {
		t.Fatal("yabancı nonce kabul edildi")
	}
}
