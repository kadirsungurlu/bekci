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
	"hash/crc32"
	"io"
	"net"
	"strconv"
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
	prodVer int16 // >0 ise Produce destekli (en yüksek sürüm)
	prodErr int16
	port    int32 // Metadata'da broker 1'in ilan ettiği port (0 = 9092)
	gotRec  string
	grpVer  int16           // >0 ise FindCoordinator/OffsetFetch/ListOffsets destekli
	commits map[int32]int64 // kayıtlı ofset (yoksa -1)
	ends    map[int32]int64 // son ofset
	grpErr  int16           // OffsetFetch üst hata kodu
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
			apis := [][3]int16{{3, 0, s.metaVer}, {17, 0, 1}, {36, 0, 2}}
			if s.prodVer > 0 {
				apis = append(apis, [3]int16{0, 0, s.prodVer})
			}
			if s.grpVer > 0 {
				apis = append(apis, [3]int16{10, 0, s.grpVer}, [3]int16{9, 0, s.grpVer}, [3]int16{2, 0, s.grpVer})
			}
			w.i32(int32(len(apis)))
			for _, k := range apis {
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
				if id == 1 && s.port > 0 {
					w.str("127.0.0.1")
					w.i32(s.port)
				} else {
					w.str("b")
					w.i32(9092)
				}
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
		case 0:
			if !authed {
				return
			}
			r.str() // transactional id
			r.i16()
			r.i32()
			r.arr()
			r.str()
			r.arr()
			r.i32()
			batch := r.take(int(r.i32()))
			code := s.prodErr
			if len(batch) < 61 || batch[16] != 2 || binary.BigEndian.Uint32(batch[17:]) != crc32.Checksum(batch[21:], crc32c) {
				code = 87 // CORRUPT_MESSAGE yerine geçen kod
			} else {
				s.gotRec = string(batch[61:])
			}
			w.i32(1)
			w.str("olaylar")
			w.i32(1)
			w.i32(0)
			w.i16(code)
			w.b = binary.BigEndian.AppendUint64(w.b, 0)
			w.b = binary.BigEndian.AppendUint64(w.b, 0)
			if ver >= 5 {
				w.b = binary.BigEndian.AppendUint64(w.b, 0)
			}
			if ver >= 8 {
				w.i32(0)
				w.i16(-1)
			}
			w.i32(0) // throttle
		case 10:
			r.str()
			if ver >= 1 {
				w.i32(0)
			}
			w.i16(0)
			if ver >= 1 {
				w.i16(-1)
			}
			w.i32(1)
			w.str("127.0.0.1")
			w.i32(s.port)
		case 9:
			r.str() // grup
			r.arr()
			tp := r.str()
			var ps []int32
			for i, n := 0, r.arr(); i < n; i++ {
				ps = append(ps, r.i32())
			}
			if ver >= 3 {
				w.i32(0)
			}
			w.i32(1)
			w.str(tp)
			w.i32(int32(len(ps)))
			for _, p := range ps {
				off, ok := s.commits[p]
				if !ok {
					off = -1
				}
				w.i32(p)
				w.b = binary.BigEndian.AppendUint64(w.b, uint64(off))
				if ver >= 5 {
					w.i32(-1)
				}
				w.str("")
				w.i16(0)
			}
			if ver >= 2 {
				w.i16(s.grpErr)
			}
		case 2:
			r.i32()
			if ver >= 2 {
				r.take(1)
			}
			r.arr()
			tp := r.str()
			var ps []int32
			for i, n := 0, r.arr(); i < n; i++ {
				ps = append(ps, r.i32())
				if ver >= 4 {
					r.i32()
				}
				r.i64()
			}
			if ver >= 2 {
				w.i32(0)
			}
			w.i32(1)
			w.str(tp)
			w.i32(int32(len(ps)))
			for _, p := range ps {
				w.i32(p)
				w.i16(0)
				w.b = binary.BigEndian.AppendUint64(w.b, ^uint64(0))
				w.b = binary.BigEndian.AppendUint64(w.b, uint64(s.ends[p]))
				if ver >= 4 {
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

func TestKafkaProduce(t *testing.T) {
	for _, pv := range []int16{3, 5, 8, 9} {
		s := &sahteKafka{metaVer: 8, leaders: []int32{1, 2}, isr: 2, prodVer: pv, sasl: true}
		addr := s.serve(t)
		_, p, _ := net.SplitHostPort(addr)
		n, _ := strconv.Atoi(p)
		s.port = int32(n)
		// önyükleme adresi "localhost" ile, lider 127.0.0.1: ayrı bağlantı + SASL
		r := kafkaRun(t, map[string]any{"brokers": "localhost:" + p, "topic": "olaylar", "produce": true, "sasl": "plain", "username": "mon", "password": "gizli"})
		if !r.Up || !strings.HasPrefix(r.Message, "2 bölüm, hepsinin lideri var (2 broker); deneme iletisi yazıldı (bölüm 0, ") {
			t.Fatalf("v%d: %+v", pv, r)
		}
		if !strings.Contains(s.gotRec, "bekci deneme ") {
			t.Fatalf("kayıt: %q", s.gotRec)
		}
		assertEnglish(t, r.Message)
	}
	for code, want := range map[int16]string{29: "Deneme iletisi yazılamadı: Konuya yazma yetkisi yok: olaylar", 19: "Deneme iletisi yazılamadı: Yeterli eşleme yok (NOT_ENOUGH_REPLICAS)", 42: "Deneme iletisi yazılamadı: Produce hata kodu 42"} {
		s := &sahteKafka{metaVer: 5, leaders: []int32{1}, isr: 2, prodVer: 7, prodErr: code}
		addr := s.serve(t)
		_, p, _ := net.SplitHostPort(addr)
		n, _ := strconv.Atoi(p)
		s.port = int32(n)
		r := kafkaRun(t, map[string]any{"brokers": addr, "topic": "olaylar", "produce": true})
		if r.Up || r.Message != want {
			t.Errorf("kod %d: %+v", code, r)
		}
		assertEnglish(t, r.Message)
	}
	// lider bulunamıyor (bölüm 0 lideri broker 2 = "b", erişilemez)
	s := &sahteKafka{metaVer: 5, leaders: []int32{2}, isr: 2, prodVer: 7}
	r := kafkaRun(t, map[string]any{"brokers": s.serve(t), "topic": "olaylar", "produce": true})
	if r.Up || !strings.HasPrefix(r.Message, "Deneme iletisi yazılamadı: Bölüm 0 liderine (b:9092) bağlanılamadı") {
		t.Errorf("lider erişilemez: %+v", r)
	}
	if _, err := (kafkaChecker{}).Normalize([]byte(`{"brokers":"a:1","produce":true}`)); err == nil {
		t.Error("konusuz produce kabul edildi")
	}
}

func TestKafkaGroupLag(t *testing.T) {
	for _, gv := range []int16{1, 2, 3, 5} {
		s := &sahteKafka{metaVer: 8, leaders: []int32{1, 1, 1}, isr: 2, grpVer: gv,
			commits: map[int32]int64{0: 100, 1: 50}, ends: map[int32]int64{0: 130, 1: 50, 2: 7}}
		addr := s.serve(t)
		_, p, _ := net.SplitHostPort(addr)
		n, _ := strconv.Atoi(p)
		s.port = int32(n)
		r := kafkaRun(t, map[string]any{"brokers": "localhost:" + p, "topic": "olaylar", "group": "isciler"})
		if !r.Up || r.Message != "3 bölüm, hepsinin lideri var (2 broker); grup isciler gecikmesi 30 (1 bölümde kayıtlı ofset yok)" {
			t.Fatalf("v%d: %+v", gv, r)
		}
		assertEnglish(t, r.Message)
		r = kafkaRun(t, map[string]any{"brokers": addr, "topic": "olaylar", "group": "isciler", "max_lag": 29})
		if r.Up || r.Message != "Tüketici grubu gecikmesi 30 > 29 (isciler, en geri bölüm 0: 30)" {
			t.Fatalf("v%d sınır: %+v", gv, r)
		}
		assertEnglish(t, r.Message)
		s.commits = nil
		r = kafkaRun(t, map[string]any{"brokers": addr, "topic": "olaylar", "group": "yok"})
		if r.Up || r.Message != "Tüketici grubu bu konuda ofset kaydetmemiş: yok" {
			t.Fatalf("v%d kayıtsız: %+v", gv, r)
		}
		assertEnglish(t, r.Message)
		if gv >= 2 {
			s.grpErr = 30
			r = kafkaRun(t, map[string]any{"brokers": addr, "topic": "olaylar", "group": "isciler"})
			if r.Up || r.Message != "Tüketici grubu gecikmesi alınamadı (isciler): Tüketici grubuna erişim yetkisi yok" {
				t.Fatalf("v%d yetki: %+v", gv, r)
			}
			assertEnglish(t, r.Message)
		}
	}
	// FindCoordinator desteklenmiyor
	s := &sahteKafka{metaVer: 8, leaders: []int32{1}, isr: 2}
	r := kafkaRun(t, map[string]any{"brokers": s.serve(t), "topic": "olaylar", "group": "g"})
	if r.Up || !strings.HasSuffix(r.Message, "Broker'ın FindCoordinator sürümü desteklenmiyor") {
		t.Errorf("sürüm yok: %+v", r)
	}
	for _, bad := range []string{`{"brokers":"a:1","group":"g"}`, `{"brokers":"a:1","topic":"t","group":"g","max_lag":-1}`} {
		if _, err := (kafkaChecker{}).Normalize([]byte(bad)); err == nil {
			t.Errorf("kabul edildi: %s", bad)
		}
	}
	out, _ := (kafkaChecker{}).Normalize([]byte(`{"brokers":"a:1","topic":"t","max_lag":5}`))
	if strings.Contains(string(out), `"max_lag":5`) {
		t.Errorf("grupsuz max_lag kaldı: %s", out)
	}
}
