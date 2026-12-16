package check

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/md5"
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

// RADIUS izleyicisi: hedefe Access-Request (RFC 2865) gönderir. Paylaşılan
// sırla doğrulanmış her yanıt (Accept, Reject, Challenge) sunucunun ayakta
// olduğunu gösterir; expect=accept iken yalnız Access-Accept çalışıyor sayılır.
// İstek Message-Authenticator taşır (RFC 3579; Blast-RADIUS sonrası çoğu
// sunucu ister); yanıtta varsa o da doğrulanır.

type RADIUSConfig struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	Secret   string `json:"secret"`
	Username string `json:"username"`
	Password string `json:"password"`
	NASID    string `json:"nas_identifier"`
	Expect   string `json:"expect"` // any | accept
}

type radiusChecker struct{}

func init() { Register("radius", radiusChecker{}) }

const (
	radAccessRequest   = 1
	radAccessAccept    = 2
	radAccessReject    = 3
	radAccessChallenge = 11

	radAttrUserName   = 1
	radAttrUserPass   = 2
	radAttrNASPort    = 5
	radAttrReplyMsg   = 18
	radAttrNASID      = 32
	radAttrMsgAuth    = 80
	radDefaultUser    = "bekci-probe"
	radResendInterval = 2 * time.Second
)

func (radiusChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c RADIUSConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	if c.Port == 0 {
		c.Port = 1812
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	if c.Secret == "" {
		return nil, invalid("Paylaşılan sır gerekli")
	}
	if len(c.Secret) > 128 {
		return nil, invalid("Paylaşılan sır en çok 128 karakter olabilir")
	}
	c.Username = strings.TrimSpace(c.Username)
	if len(c.Username) > 253 || len(c.NASID) > 253 {
		return nil, invalid("Kullanıcı adı ve NAS kimliği en çok 253 karakter olabilir")
	}
	if len(c.Password) > 128 {
		return nil, invalid("Parola en çok 128 karakter olabilir")
	}
	c.NASID = strings.TrimSpace(c.NASID)
	switch c.Expect {
	case "":
		c.Expect = "any"
	case "any", "accept":
	default:
		return nil, invalid("Beklenen yanıt any ya da accept olmalı")
	}
	return encode(c), nil
}

func (radiusChecker) Target(raw json.RawMessage) string {
	var c RADIUSConfig
	json.Unmarshal(raw, &c)
	return "radius:" + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func radAttr(b *bytes.Buffer, typ byte, val []byte) {
	b.WriteByte(typ)
	b.WriteByte(byte(len(val) + 2))
	b.Write(val)
}

// radHidePassword User-Password gizlemesi (RFC 2865 5.2).
func radHidePassword(pass, secret string, auth []byte) []byte {
	p := []byte(pass)
	n := (len(p) + 15) / 16 * 16
	if n == 0 {
		n = 16
	}
	pad := make([]byte, n)
	copy(pad, p)
	out := make([]byte, n)
	prev := auth
	for i := 0; i < n; i += 16 {
		h := md5.New()
		h.Write([]byte(secret))
		h.Write(prev)
		sum := h.Sum(nil)
		for j := 0; j < 16; j++ {
			out[i+j] = pad[i+j] ^ sum[j]
		}
		prev = out[i : i+16]
	}
	return out
}

// radRequest Access-Request paketini kurar (Message-Authenticator dahil).
func radRequest(c RADIUSConfig, id byte, auth []byte) []byte {
	var attrs bytes.Buffer
	user := c.Username
	if user == "" {
		user = radDefaultUser
	}
	radAttr(&attrs, radAttrUserName, []byte(user))
	radAttr(&attrs, radAttrUserPass, radHidePassword(c.Password, c.Secret, auth))
	nas := c.NASID
	if nas == "" {
		nas = "bekci"
	}
	radAttr(&attrs, radAttrNASID, []byte(nas))
	radAttr(&attrs, radAttrNASPort, []byte{0, 0, 0, 0})
	maPos := attrs.Len() + 2
	radAttr(&attrs, radAttrMsgAuth, make([]byte, 16))
	pkt := make([]byte, 20+attrs.Len())
	pkt[0], pkt[1] = radAccessRequest, id
	binary.BigEndian.PutUint16(pkt[2:], uint16(len(pkt)))
	copy(pkt[4:20], auth)
	copy(pkt[20:], attrs.Bytes())
	m := hmac.New(md5.New, []byte(c.Secret))
	m.Write(pkt)
	copy(pkt[20+maPos:], m.Sum(nil))
	return pkt
}

var (
	errRadBad    = errors.New("radius: malformed")
	errRadSecret = errors.New("radius: authenticator mismatch")
)

type radResp struct {
	Code  byte
	Reply string
}

// radParse yanıtı doğrular: biçim, Response Authenticator ve varsa
// Message-Authenticator. id eşleşmeyen paket için ok=false döner.
func radParse(pkt []byte, id byte, reqAuth []byte, secret string) (r radResp, ok bool, err error) {
	if len(pkt) < 20 {
		return r, false, errRadBad
	}
	ln := int(binary.BigEndian.Uint16(pkt[2:]))
	if ln < 20 || ln > len(pkt) {
		return r, false, errRadBad
	}
	pkt = pkt[:ln]
	if pkt[1] != id {
		return r, false, nil
	}
	h := md5.New()
	h.Write(pkt[:4])
	h.Write(reqAuth)
	h.Write(pkt[20:])
	h.Write([]byte(secret))
	if !hmac.Equal(h.Sum(nil), pkt[4:20]) {
		return r, true, errRadSecret
	}
	r.Code = pkt[0]
	for i := 20; i < ln; {
		if i+2 > ln || pkt[i+1] < 2 || i+int(pkt[i+1]) > ln {
			return r, true, errRadBad
		}
		typ, l := pkt[i], int(pkt[i+1])
		val := pkt[i+2 : i+l]
		switch typ {
		case radAttrReplyMsg:
			if r.Reply == "" {
				r.Reply = string(val)
			}
		case radAttrMsgAuth:
			if l != 18 {
				return r, true, errRadBad
			}
			cp := append([]byte(nil), pkt...)
			copy(cp[4:20], reqAuth)
			for j := 0; j < 16; j++ {
				cp[i+2+j] = 0
			}
			m := hmac.New(md5.New, []byte(secret))
			m.Write(cp)
			if !hmac.Equal(m.Sum(nil), val) {
				return r, true, errRadSecret
			}
		}
		i += l
	}
	return r, true, nil
}

func radCodeName(c byte) string {
	switch c {
	case radAccessAccept:
		return "Access-Accept"
	case radAccessReject:
		return "Access-Reject"
	case radAccessChallenge:
		return "Access-Challenge"
	}
	return ""
}

func (radiusChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c RADIUSConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if c.Port == 0 {
		c.Port = 1812
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("radius", raw, addr).network(c.Host, c.Port, false)
	defer dg.attach(ctx, &res)
	conn, err := netguard.DialContext(ctx, "udp", addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(10 * time.Second)
	}
	idb := make([]byte, 1)
	auth := make([]byte, 16)
	rand.Read(idb)
	rand.Read(auth)
	pkt := radRequest(c, idb[0], auth)
	start := time.Now()
	buf := make([]byte, 4096)
	var resp radResp
	for got := false; !got; {
		if _, err := conn.Write(pkt); err != nil {
			return down(describeErr(ctx, err))
		}
		next := time.Now().Add(radResendInterval)
		if next.After(deadline) {
			next = deadline
		}
		conn.SetReadDeadline(next)
		for {
			n, err := conn.Read(buf)
			if err != nil {
				var ne net.Error
				if errors.As(err, &ne) && ne.Timeout() {
					if time.Now().Before(deadline.Add(-50 * time.Millisecond)) {
						break // yeniden gönder (UDP kaybı)
					}
					return down("RADIUS yanıtı gelmedi (zaman aşımı; sır ya da istemci kaydı yanlış olabilir)")
				}
				return down(describeErr(ctx, err))
			}
			r, mine, perr := radParse(buf[:n], idb[0], auth, c.Secret)
			if !mine {
				continue
			}
			if errors.Is(perr, errRadSecret) {
				return Result{PingMs: time.Since(start).Milliseconds(), Message: "RADIUS yanıtı doğrulanamadı (paylaşılan sır yanlış)"}
			}
			if perr != nil {
				return down("RADIUS yanıtı bozuk")
			}
			resp, got = r, true
			break
		}
	}
	ms := time.Since(start).Milliseconds()
	name := radCodeName(resp.Code)
	if name == "" {
		return Result{PingMs: ms, Message: fmt.Sprintf("Beklenmeyen RADIUS yanıt kodu %d", resp.Code)}
	}
	msg := fmt.Sprintf("RADIUS %s", name)
	if rm := strings.TrimSpace(resp.Reply); rm != "" {
		if len(rm) > 80 {
			rm = rm[:80]
		}
		msg = fmt.Sprintf("RADIUS %s: %s", name, rm)
	}
	if c.Expect == "accept" && resp.Code != radAccessAccept {
		return Result{PingMs: ms, Message: msg}
	}
	return Result{Up: true, PingMs: ms, Message: msg}
}
