package check

import (
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// NTP izleyicisi: hedefe tek bir SNTP (RFC 4330) isteği gönderir; yanıttan
// saat farkı (offset) ve stratum hesaplanır. Fark max_offset_ms'i, stratum
// max_stratum'u (0 = denetlenmez) aşarsa izleyici kapalı sayılır. PingMs
// gidiş-dönüş gecikmesidir (yanıtın sunucuda bekleme süresi düşülür).

const ntpDefaultMaxOffsetMs = 500

type NTPConfig struct {
	Host        string `json:"host"`
	Port        int    `json:"port"`
	MaxOffsetMs int    `json:"max_offset_ms"`
	MaxStratum  int    `json:"max_stratum"` // 0 = denetlenmez
}

type ntpChecker struct{}

func init() { Register("ntp", ntpChecker{}) }

func (ntpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c NTPConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 123
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.MaxOffsetMs == 0 {
		c.MaxOffsetMs = ntpDefaultMaxOffsetMs
	}
	if c.MaxOffsetMs < 1 || c.MaxOffsetMs > 3600000 {
		return nil, invalid("Saat farkı sınırı 1-3600000 ms arasında olmalı")
	}
	if c.MaxStratum < 0 || c.MaxStratum > 15 {
		return nil, invalid("Stratum sınırı 0-15 arasında olmalı")
	}
	return encode(c), nil
}

func (ntpChecker) Target(raw json.RawMessage) string {
	var c NTPConfig
	json.Unmarshal(raw, &c)
	if c.Port == 0 || c.Port == 123 {
		return c.Host
	}
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// ntpEpoch 1900-01-01 ile Unix başlangıcı arasındaki saniye.
const ntpEpoch = 2208988800

func ntpTime(b []byte) time.Time {
	sec := binary.BigEndian.Uint32(b[0:4])
	frac := binary.BigEndian.Uint32(b[4:8])
	ns := (int64(frac) * 1e9) >> 32
	return time.Unix(int64(sec)-ntpEpoch, ns)
}

func putNTPTime(b []byte, t time.Time) {
	sec := uint32(t.Unix() + ntpEpoch)
	frac := uint32((int64(t.Nanosecond()) << 32) / 1e9)
	binary.BigEndian.PutUint32(b[0:4], sec)
	binary.BigEndian.PutUint32(b[4:8], frac)
}

// ntpResult tek isteğin sonucu.
type ntpResult struct {
	Offset  time.Duration
	Delay   time.Duration
	Stratum int
	RefID   string
}

var errNTPKoD = errors.New("kod")

// ntpQuery tek SNTP isteği yapar. İstek damgası rastgele (yanıt sahteciliğine
// karşı origin eşleşmesi), gerçek gönderim zamanı yerelde tutulur.
func ntpQuery(ctx context.Context, addr string) (ntpResult, error) {
	var r ntpResult
	conn, err := netguard.DialContext(ctx, "udp", addr)
	if err != nil {
		return r, err
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(10 * time.Second))
	}
	req := make([]byte, 48)
	req[0] = 0x23 // LI=0, VN=4, Mode=3 (istemci)
	rand.Read(req[40:48])
	t1 := time.Now()
	if _, err := conn.Write(req); err != nil {
		return r, err
	}
	resp := make([]byte, 128)
	for {
		n, err := conn.Read(resp)
		if err != nil {
			return r, err
		}
		t4 := time.Now()
		if n < 48 || resp[0]&0x07 != 4 || string(resp[24:32]) != string(req[40:48]) {
			continue // ilgisiz ya da bozuk paket: süre dolana dek bekle
		}
		r.Stratum = int(resp[1])
		if r.Stratum == 0 {
			r.RefID = strings.TrimRight(string(resp[12:16]), "\x00")
			if ntpUnsyncKiss(r.RefID) {
				return r, errNTPUnsync
			}
			return r, errNTPKoD
		}
		if resp[0]>>6 == 3 {
			return r, errNTPUnsync
		}
		t2, t3 := ntpTime(resp[32:40]), ntpTime(resp[40:48])
		// Sunucu damgaları gerçek zamana göre; istek damgası rastgele
		// olduğundan t1 yerel saatten alınır (monotonik fark t4-t1).
		rtt := t4.Sub(t1)
		r.Delay = rtt - t3.Sub(t2)
		if r.Delay < 0 {
			r.Delay = 0
		}
		r.Offset = (t2.Sub(t1) + t3.Sub(t4)) / 2
		return r, nil
	}
}

var errNTPUnsync = errors.New("unsync")

// ntpUnsyncKiss stratum 0 yanıtının ret değil eşitlenmemiş saat olduğunu
// söyler: chrony kodu boş bırakır, ntpd ilk eşitlemeye dek INIT, saati
// sıçratınca STEP yazar. Metin olmayan kod da ret kodu sayılmaz.
func ntpUnsyncKiss(code string) bool {
	if code == "" || code == "INIT" || code == "STEP" {
		return true
	}
	for i := 0; i < len(code); i++ {
		if code[i] < 0x20 || code[i] > 0x7e {
			return true
		}
	}
	return false
}

func (ntpChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c NTPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if c.MaxOffsetMs <= 0 {
		c.MaxOffsetMs = ntpDefaultMaxOffsetMs
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("ntp", raw, addr).network(c.Host, c.Port, false)
	defer dg.attach(ctx, &res)
	r, err := ntpQuery(ctx, addr)
	switch {
	case errors.Is(err, errNTPKoD):
		return down(fmt.Sprintf("NTP sunucusu isteği reddetti (Kiss-o'-Death: %s)", r.RefID))
	case errors.Is(err, errNTPUnsync):
		return down("NTP sunucusu eşitlenmemiş (alarm durumu)")
	case err != nil:
		var ne net.Error
		if errors.As(err, &ne) && ne.Timeout() && ctx.Err() == nil {
			return down("NTP yanıtı gelmedi (zaman aşımı)")
		}
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	off := r.Offset.Milliseconds()
	ping := r.Delay.Milliseconds()
	abs := off
	if abs < 0 {
		abs = -abs
	}
	if abs > int64(c.MaxOffsetMs) {
		return Result{PingMs: ping, Message: fmt.Sprintf("Saat farkı %d ms, sınır %d ms (stratum %d)", off, c.MaxOffsetMs, r.Stratum)}
	}
	if c.MaxStratum > 0 && r.Stratum > c.MaxStratum {
		return Result{PingMs: ping, Message: fmt.Sprintf("Stratum %d, sınır %d (saat farkı %d ms)", r.Stratum, c.MaxStratum, off)}
	}
	return Result{Up: true, PingMs: ping, Message: fmt.Sprintf("Saat farkı %d ms, stratum %d", off, r.Stratum)}
}
