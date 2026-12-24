package check

import (
	"bufio"
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// ClamAV izleyicisi (ÜRÜN-230): clamd TCP soketi (varsayılan 3310).
//   - "zVERSION" gönderilir; yanıt "ClamAV 1.4.1/27500/Thu Dec 18 09:21:01 2026"
//     biçimindedir (motor sürümü / imza veritabanı sürümü / veritabanı tarihi),
//   - max_sig_age_h > 0: imza veritabanı tarihi bu kadar saatten eskiyse
//     (freshclam çalışmıyor) çalışmıyor sayılır; tarih okunamazsa da çalışmıyor,
//   - scan_test: EICAR test dizisi INSTREAM ile taranır; FOUND dönmezse
//     (tarama motoru imza yüklememiş ya da bozuk) çalışmıyor sayılır.
// clamd her komuttan sonra bağlantıyı kapatır; her komut ayrı bağlantıdır.

type ClamAVConfig struct {
	Host       string `json:"host"`
	Port       int    `json:"port"`
	MaxSigAgeH int    `json:"max_sig_age_h,omitempty"`
	ScanTest   bool   `json:"scan_test,omitempty"`
}

type clamavChecker struct{}

func init() { Register("clamav", clamavChecker{}) }

func (clamavChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c ClamAVConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 3310
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.MaxSigAgeH < 0 || c.MaxSigAgeH > 8760 {
		return nil, invalid("İmza yaşı sınırı 0-8760 saat arasında olmalı")
	}
	return encode(c), nil
}

func (clamavChecker) Target(raw json.RawMessage) string {
	var c ClamAVConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// clamEicar standart antivirüs deneme dizisi; kaynak dosyanın kendisi
// tarayıcılara takılmasın diye parçalı tutulur.
func clamEicar() []byte {
	return []byte(`X5O!P%@AP[4\PZX54(P^)7CC)7}$` + "EICAR-STANDARD-" + "ANTIVIRUS-TEST-" + "FILE!$H+H*")
}

// clamCmd tek bağlantıda komut gönderir (z önekli, NUL sonlu), NUL'a kadar okur.
// stream doluysa INSTREAM parçaları gönderilir.
func clamCmd(ctx context.Context, addr, cmd string, stream []byte) (string, error) {
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return "", err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	var b bytes.Buffer
	b.WriteString("z" + cmd + "\x00")
	if stream != nil {
		var n [4]byte
		binary.BigEndian.PutUint32(n[:], uint32(len(stream)))
		b.Write(n[:])
		b.Write(stream)
		b.Write([]byte{0, 0, 0, 0})
	}
	if _, err := conn.Write(b.Bytes()); err != nil {
		return "", err
	}
	r := bufio.NewReader(&limitedConn{conn, 4096})
	line, err := r.ReadString(0)
	if err != nil && line == "" {
		return "", err
	}
	return strings.TrimSpace(strings.TrimRight(line, "\x00")), nil
}

type limitedConn struct {
	c net.Conn
	n int
}

func (l *limitedConn) Read(p []byte) (int, error) {
	if l.n <= 0 {
		return 0, fmt.Errorf("clam-proto:uzun")
	}
	if len(p) > l.n {
		p = p[:l.n]
	}
	n, err := l.c.Read(p)
	l.n -= n
	return n, err
}

type clamVersion struct {
	engine string
	db     int64
	dbTime time.Time // sıfırsa okunamadı
}

// parseClamVersion "ClamAV 1.4.1/27500/Thu Dec 18 09:21:01 2026"; veritabanı
// yüklenmemişse yalnız "ClamAV 1.4.1" döner.
func parseClamVersion(s string) (clamVersion, bool) {
	rest, ok := strings.CutPrefix(s, "ClamAV ")
	if !ok {
		return clamVersion{}, false
	}
	parts := strings.SplitN(rest, "/", 3)
	v := clamVersion{engine: strings.TrimSpace(parts[0])}
	if len(parts) == 3 {
		v.db, _ = strconv.ParseInt(parts[1], 10, 64)
		if t, err := time.Parse("Mon Jan _2 15:04:05 2006", strings.Join(strings.Fields(parts[2]), " ")); err == nil {
			v.dbTime = t
		} else if t, err := time.Parse("Mon Jan 2 15:04:05 2006", strings.Join(strings.Fields(parts[2]), " ")); err == nil {
			v.dbTime = t
		}
	}
	return v, v.engine != ""
}

func (clamavChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c ClamAVConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	start := time.Now()
	resp, err := clamCmd(ctx, addr, "VERSION", nil)
	if err != nil {
		if strings.HasPrefix(err.Error(), "clam-proto:") {
			return Result{Up: false, PingMs: msSince(start), Message: "Yanıt ClamAV (clamd) protokolüne uymuyor"}
		}
		return down(describeErr(ctx, err))
	}
	ping := msSince(start)
	if resp == "COMMAND UNAVAILABLE" { // clamd 1.5+: EnableVersionCommand no
		if c.MaxSigAgeH > 0 {
			return Result{Up: false, PingMs: ping, Message: "ClamAV VERSION komutu kapalı, imza yaşı okunamıyor: clamd.conf'ta EnableVersionCommand yes yapın ya da imza yaşı sınırını 0 bırakın"}
		}
		pong, err := clamCmd(ctx, addr, "PING", nil)
		if err != nil {
			return down(describeErr(ctx, err))
		}
		if pong != "PONG" {
			return Result{Up: false, PingMs: ping, Message: "Yanıt ClamAV (clamd) protokolüne uymuyor"}
		}
		return clamVerdict(ctx, c, addr, clamVersion{engine: "?"}, ping, time.Now())
	}
	v, ok := parseClamVersion(resp)
	if !ok {
		return Result{Up: false, PingMs: ping, Message: "Yanıt ClamAV (clamd) protokolüne uymuyor"}
	}
	return clamVerdict(ctx, c, addr, v, ping, time.Now())
}

func clamVerdict(ctx context.Context, c ClamAVConfig, addr string, v clamVersion, ping int64, now time.Time) Result {
	age := -1
	if c.MaxSigAgeH > 0 {
		if v.dbTime.IsZero() {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClamAV %s: imza veritabanı tarihi okunamadı", v.engine)}
		}
		// clamd tarihi sunucunun yerel saatiyle yazar; saat dilimi bilinmez,
		// UTC kabul edilir (birkaç saatlik sapma sınırın yanında küçük kalır).
		h := int(now.Sub(v.dbTime).Hours())
		if h < 0 {
			h = 0
		}
		if h > c.MaxSigAgeH {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClamAV imza veritabanı %d saatlik (sınır %d, sürüm %d); freshclam çalışıyor mu?", h, c.MaxSigAgeH, v.db)}
		}
		age = h
	}
	if c.ScanTest {
		resp, err := clamCmd(ctx, addr, "INSTREAM", clamEicar())
		if err != nil {
			return Result{Up: false, PingMs: ping, Message: "ClamAV deneme taraması başarısız: " + describeErr(ctx, err)}
		}
		if !strings.HasSuffix(resp, "FOUND") {
			return Result{Up: false, PingMs: ping, Message: fmt.Sprintf("ClamAV EICAR deneme dizisini algılamadı: %s", clamShort(resp))}
		}
	}
	msg := fmt.Sprintf("ClamAV %s", v.engine)
	switch {
	case v.db > 0 && age >= 0 && c.ScanTest:
		msg = fmt.Sprintf("ClamAV %s, imza %d (%d saatlik), EICAR algılandı", v.engine, v.db, age)
	case v.db > 0 && age >= 0:
		msg = fmt.Sprintf("ClamAV %s, imza %d (%d saatlik)", v.engine, v.db, age)
	case v.db > 0 && c.ScanTest:
		msg = fmt.Sprintf("ClamAV %s, imza %d, EICAR algılandı", v.engine, v.db)
	case v.db > 0:
		msg = fmt.Sprintf("ClamAV %s, imza %d", v.engine, v.db)
	case c.ScanTest:
		msg = fmt.Sprintf("ClamAV %s, EICAR algılandı", v.engine)
	}
	return Result{Up: true, PingMs: ping, Message: msg}
}

func clamShort(s string) string {
	if len(s) > 120 {
		return s[:120]
	}
	return s
}
