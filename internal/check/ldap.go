package check

import (
	"bufio"
	"bytes"
	"context"
	"crypto/tls"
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

// LDAP izleyicisi (ÜRÜN-98): kütüphanesiz BER ile LDAPv3 simple bind (anonim
// ya da DN + parola), isteğe bağlı StartTLS (RFC 4511 4.14) ya da baştan TLS
// (LDAPS, 636) ve isteğe bağlı temel kayıt araması (scope base, süzgeç
// (objectClass=*), öznitelik istenmez). Active Directory ve OpenLDAP ile
// uyumlu; arama sonucu kayıt dönmezse izleyici çalışmıyor sayılır.
type LDAPConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Security  string `json:"security"` // none, starttls, tls
	IgnoreTLS bool   `json:"ignore_tls"`
	BindDN    string `json:"bind_dn"` // boş = anonim bind
	Password  string `json:"password"`
	BaseDN    string `json:"base_dn"` // boş = arama yok
}

type ldapChecker struct{}

func init() { Register("ldap", ldapChecker{}) }

const (
	ldapStartTLSOID = "1.3.6.1.4.1.1466.20037"
	ldapMaxMsg      = 1 << 20 // tek ileti sınırı
	ldapMaxEntries  = 16      // base aramada fazlası beklenmez
)

// ldapNoPassword: RFC 4513 5.1.2 parolasız DN bind'i (unauthenticated bind)
// kimliği sınamaz; bazı sunucular buna "tamam" der, yanlış yeşil olur.
const ldapNoPassword = "Bağlanma DN'si için parola gerekli"

func (ldapChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c LDAPConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	c.Security = strings.ToLower(strings.TrimSpace(c.Security))
	if c.Security == "" {
		c.Security = "none"
	}
	if !mailSecurity[c.Security] {
		return nil, invalid("Geçersiz güvenlik modu: %s", c.Security)
	}
	if c.Port == 0 {
		c.Port = 389
		if c.Security == "tls" {
			c.Port = 636
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.BindDN = strings.TrimSpace(c.BindDN)
	c.BaseDN = strings.TrimSpace(c.BaseDN)
	if c.BindDN == "" && c.Password != "" {
		return nil, invalid("Parola için bağlanma DN'si gerekli")
	}
	if c.BindDN != "" && c.Password == "" {
		return nil, invalid(ldapNoPassword)
	}
	if len(c.BindDN) > 1024 || len(c.BaseDN) > 1024 || len(c.Password) > 1024 {
		return nil, invalid("DN ya da parola çok uzun")
	}
	return encode(c), nil
}

func (ldapChecker) Target(raw json.RawMessage) string {
	var c LDAPConfig
	json.Unmarshal(raw, &c)
	scheme := "ldap://"
	if c.Security == "tls" {
		scheme = "ldaps://"
	}
	return scheme + net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

// --- BER ---

// berTLV tek BER öğesi (etiket + içerik; yalnız tek baytlık etiketler).
type berTLV struct {
	tag byte
	val []byte
}

func berLen(n int) []byte {
	if n < 0x80 {
		return []byte{byte(n)}
	}
	var b []byte
	for v := n; v > 0; v >>= 8 {
		b = append([]byte{byte(v)}, b...)
	}
	return append([]byte{0x80 | byte(len(b))}, b...)
}

func ber(tag byte, parts ...[]byte) []byte {
	body := bytes.Join(parts, nil)
	out := append([]byte{tag}, berLen(len(body))...)
	return append(out, body...)
}

func berInt(tag byte, v int) []byte {
	var b []byte
	for {
		b = append([]byte{byte(v)}, b...)
		v >>= 8
		if v == 0 && b[0] < 0x80 {
			break
		}
	}
	return ber(tag, b)
}

func berStr(tag byte, s string) []byte { return ber(tag, []byte(s)) }

// berParse b'nin başındaki öğeyi ve kalanı döndürür.
func berParse(b []byte) (berTLV, []byte, error) {
	if len(b) < 2 {
		return berTLV{}, nil, errLDAPBad
	}
	tag := b[0]
	if tag&0x1f == 0x1f {
		return berTLV{}, nil, errLDAPBad
	}
	n, off := int(b[1]), 2
	if n&0x80 != 0 {
		k := n & 0x7f
		if k == 0 || k > 4 || len(b) < 2+k {
			return berTLV{}, nil, errLDAPBad
		}
		n = 0
		for _, x := range b[2 : 2+k] {
			n = n<<8 | int(x)
		}
		off = 2 + k
	}
	if n < 0 || len(b)-off < n {
		return berTLV{}, nil, errLDAPBad
	}
	return berTLV{tag, b[off : off+n]}, b[off+n:], nil
}

func berToInt(v []byte) int {
	n := 0
	for i, x := range v {
		if i == 0 && x&0x80 != 0 {
			n = -1
		}
		n = n<<8 | int(x)
	}
	return n
}

var errLDAPBad = errors.New("LDAP yanıtı bozuk")

// ldapReadMsg akıştan bir LDAPMessage okur (SEQUENCE çerçevesi).
func ldapReadMsg(r *bufio.Reader) ([]byte, error) {
	hdr := make([]byte, 2)
	if _, err := io.ReadFull(r, hdr); err != nil {
		return nil, err
	}
	if hdr[0] != 0x30 {
		return nil, errLDAPBad
	}
	n := int(hdr[1])
	if n&0x80 != 0 {
		k := n & 0x7f
		if k == 0 || k > 4 {
			return nil, errLDAPBad
		}
		lb := make([]byte, k)
		if _, err := io.ReadFull(r, lb); err != nil {
			return nil, err
		}
		n = 0
		for _, x := range lb {
			n = n<<8 | int(x)
		}
	}
	if n < 0 || n > ldapMaxMsg {
		return nil, errLDAPBad
	}
	body := make([]byte, n)
	if _, err := io.ReadFull(r, body); err != nil {
		return nil, err
	}
	return body, nil
}

// ldapResult LDAPResult (sonuç kodu + tanı iletisi).
type ldapResult struct {
	op   byte
	code int
	diag string
}

// ldapParseMsg ileti kimliğini, işlem etiketini ve (varsa) LDAPResult'u çıkarır.
func ldapParseMsg(body []byte) (id int, op berTLV, res ldapResult, err error) {
	idT, rest, err := berParse(body)
	if err != nil || idT.tag != 0x02 {
		return 0, op, res, errLDAPBad
	}
	op, _, err = berParse(rest)
	if err != nil {
		return 0, op, res, err
	}
	res.op = op.tag
	switch op.tag {
	case 0x61, 0x65, 0x78: // BindResponse, SearchResultDone, ExtendedResponse
		codeT, r2, err := berParse(op.val)
		if err != nil || codeT.tag != 0x0a {
			return 0, op, res, errLDAPBad
		}
		res.code = berToInt(codeT.val)
		if _, r3, err := berParse(r2); err == nil { // matchedDN
			if d, _, err := berParse(r3); err == nil {
				res.diag = string(d.val)
			}
		}
	}
	return berToInt(idT.val), op, res, nil
}

var ldapCodeNames = map[int]string{
	1: "operationsError", 2: "protocolError", 7: "authMethodNotSupported",
	8: "strongerAuthRequired", 10: "referral", 11: "adminLimitExceeded",
	13: "confidentialityRequired", 32: "noSuchObject", 34: "invalidDNSyntax",
	48: "inappropriateAuthentication", 49: "invalidCredentials",
	50: "insufficientAccessRights", 51: "busy", 52: "unavailable",
	53: "unwillingToPerform", 80: "other",
}

func (r ldapResult) text() string {
	s := strconv.Itoa(r.code)
	if n := ldapCodeNames[r.code]; n != "" {
		s = n + " (" + s + ")"
	}
	if d := strings.TrimSpace(strings.Trim(r.diag, "\x00")); d != "" {
		s += ": " + truncate(d, 100)
	}
	return s
}

// ldapConn tek bağlantı üstünde sıralı istek/yanıt.
type ldapConn struct {
	conn net.Conn
	r    *bufio.Reader
	id   int
}

func newLDAPConn(c net.Conn) *ldapConn { return &ldapConn{conn: c, r: bufio.NewReader(c)} }

func (l *ldapConn) send(op []byte) (int, error) {
	l.id++
	_, err := l.conn.Write(ber(0x30, berInt(0x02, l.id), op))
	return l.id, err
}

// await id'li yanıtları okur; done etiketi gelince LDAPResult'la döner.
// onOp ara yanıtları (arama kaydı) görür.
func (l *ldapConn) await(id int, done byte, onOp func(berTLV) error) (ldapResult, error) {
	for {
		body, err := l.ldapRead()
		if err != nil {
			return ldapResult{}, err
		}
		gid, op, res, err := ldapParseMsg(body)
		if err != nil {
			return res, err
		}
		if gid == 0 && op.tag == 0x78 { // Notice of Disconnection
			return res, fmt.Errorf("sunucu bağlantıyı kapattı: %s", res.text())
		}
		if gid != id {
			continue
		}
		if op.tag == done {
			return res, nil
		}
		if onOp != nil {
			if err := onOp(op); err != nil {
				return res, err
			}
		}
	}
}

func (l *ldapConn) ldapRead() ([]byte, error) { return ldapReadMsg(l.r) }

func (l *ldapConn) bind(dn, pass string) (ldapResult, error) {
	id, err := l.send(ber(0x60, berInt(0x02, 3), berStr(0x04, dn), berStr(0x80, pass)))
	if err != nil {
		return ldapResult{}, err
	}
	return l.await(id, 0x61, nil)
}

func (l *ldapConn) startTLS() (ldapResult, error) {
	id, err := l.send(ber(0x77, berStr(0x80, ldapStartTLSOID)))
	if err != nil {
		return ldapResult{}, err
	}
	return l.await(id, 0x78, nil)
}

// searchBase base kapsamında (objectClass=*) araması; dönen kayıt sayısı.
func (l *ldapConn) searchBase(base string, timeLimit int) (int, ldapResult, error) {
	req := ber(0x63,
		berStr(0x04, base),
		berInt(0x0a, 0), // scope baseObject
		berInt(0x0a, 0), // derefAliases never
		berInt(0x02, 1), // sizeLimit
		berInt(0x02, timeLimit),
		[]byte{0x01, 0x01, 0x00}, // typesOnly false
		berStr(0x87, "objectClass"),
		ber(0x30, berStr(0x04, "1.1")), // öznitelik isteme
	)
	id, err := l.send(req)
	if err != nil {
		return 0, ldapResult{}, err
	}
	n := 0
	res, err := l.await(id, 0x65, func(op berTLV) error {
		if op.tag == 0x64 {
			n++
			if n > ldapMaxEntries {
				return errLDAPBad
			}
		}
		return nil
	})
	return n, res, err
}

func (l *ldapConn) unbind() {
	l.id++
	l.conn.Write(ber(0x30, berInt(0x02, l.id), []byte{0x42, 0x00}))
}

func (ldapChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c LDAPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("ldap", raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)
	if c.BindDN != "" && c.Password == "" { // bu kuraldan önce kaydedilmiş ayar
		dg.failClass(PhaseConfig, ClassConfig)
		return down(ldapNoPassword)
	}

	start := time.Now()
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	deadline, ok := ctx.Deadline()
	if !ok {
		deadline = time.Now().Add(30 * time.Second)
	}
	conn.SetDeadline(deadline)

	tlsCfg := &tls.Config{ServerName: c.Host, InsecureSkipVerify: c.IgnoreTLS}
	var cert *CertInfo
	if c.Security == "tls" {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.fail(ctx, PhaseTLS, err)
			return down(describeErr(ctx, err))
		}
		cert = certInfoFromState(tc.ConnectionState())
		conn = tc
	}
	lc := newLDAPConn(conn)
	if c.Security == "starttls" {
		r, err := lc.startTLS()
		if err != nil {
			dg.fail(ctx, PhaseSTARTTLS, err)
			return down("StartTLS yanıtı alınamadı: " + describeErr(ctx, err))
		}
		if r.code != 0 {
			dg.failClass(PhaseSTARTTLS, ClassProtocol)
			return down("StartTLS reddedildi: " + r.text())
		}
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.fail(ctx, PhaseTLS, err)
			return down(describeErr(ctx, err))
		}
		cert = certInfoFromState(tc.ConnectionState())
		lc = newLDAPConn(tc)
		lc.id = 1
	}

	br, err := lc.bind(c.BindDN, c.Password)
	if err != nil {
		dg.fail(ctx, PhaseAuth, err)
		return down("Bind yanıtı alınamadı: " + describeErr(ctx, err))
	}
	if br.code != 0 {
		dg.failClass(PhaseAuth, ClassAuth)
		return down("Bind reddedildi: " + br.text())
	}
	who := "anonim"
	if c.BindDN != "" {
		who = truncate(c.BindDN, 80)
	}
	msg := "LDAP bind tamam (" + who + ")"
	if c.BaseDN != "" {
		tl := int(time.Until(deadline) / time.Second)
		if tl < 1 {
			tl = 1
		}
		n, sr, err := lc.searchBase(c.BaseDN, tl)
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			return down("Arama yanıtı alınamadı: " + describeErr(ctx, err))
		}
		if sr.code != 0 {
			dg.failClass(PhaseQuery, ClassNotFound)
			return down("Arama başarısız: " + sr.text())
		}
		if n == 0 {
			dg.failClass(PhaseQuery, ClassNotFound)
			return down("Arama kayıt döndürmedi: " + truncate(c.BaseDN, 80))
		}
		msg = "LDAP bind ve arama tamam (" + truncate(c.BaseDN, 80) + ")"
	}
	lc.unbind()
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: msg, Cert: cert}
}
