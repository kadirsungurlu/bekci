package check

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// IMAP ve POP3 izleyicileri (ÜRÜN-33): karşılama, yetenek listesi (IMAP
// CAPABILITY, POP3 CAPA), isteğe bağlı STARTTLS/STLS ya da baştan TLS
// (993/995) ve kullanıcı adı verilirse giriş (IMAP LOGIN, POP3 USER/PASS).
// Kütüphanesiz satır protokolü; posta okunmaz, kutu seçilmez.
type MailConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Security  string `json:"security"` // none, starttls, tls
	IgnoreTLS bool   `json:"ignore_tls"`
	Username  string `json:"username"` // boş = yalnız karşılama + yetenek
	Password  string `json:"password"`
}

var mailSecurity = map[string]bool{"none": true, "starttls": true, "tls": true}

// mailLineMax tek yanıt satırı sınırı; mailLinesMax çok satırlı yanıt sınırı.
const (
	mailLineMax  = 8192
	mailLinesMax = 200
)

type mailChecker struct {
	imap bool
}

func init() {
	Register("imap", mailChecker{imap: true})
	Register("pop3", mailChecker{})
}

func (m mailChecker) name() string {
	if m.imap {
		return "IMAP"
	}
	return "POP3"
}

func (m mailChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MailConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.Host = strings.TrimSpace(c.Host)
	if c.Host == "" {
		return nil, invalid("Sunucu adresi gerekli")
	}
	c.Security = strings.ToLower(strings.TrimSpace(c.Security))
	if c.Security == "" {
		c.Security = "tls"
	}
	if !mailSecurity[c.Security] {
		return nil, invalid("Geçersiz güvenlik modu: %s", c.Security)
	}
	if c.Port == 0 {
		switch {
		case m.imap && c.Security == "tls":
			c.Port = 993
		case m.imap:
			c.Port = 143
		case c.Security == "tls":
			c.Port = 995
		default:
			c.Port = 110
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	if c.Username == "" {
		c.Password = ""
	}
	if strings.ContainsAny(c.Username+c.Password, "\r\n\x00") {
		return nil, invalid("Satır sonu karakteri kullanılamaz")
	}
	if len(c.Username) > 256 || len(c.Password) > 1024 {
		return nil, invalid("Kullanıcı adı ya da parola çok uzun")
	}
	return encode(c), nil
}

func (mailChecker) Target(raw json.RawMessage) string {
	var c MailConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (mailChecker) CertExpiryEnabled(raw json.RawMessage) bool {
	var c MailConfig
	json.Unmarshal(raw, &c)
	return c.Security == "starttls" || c.Security == "tls"
}

// mailConn tek satırlık okuma/yazma; satır uzunluğu sınırlı.
type mailConn struct {
	conn net.Conn
	r    *bufio.Reader
}

func newMailConn(c net.Conn) *mailConn {
	return &mailConn{conn: c, r: bufio.NewReaderSize(c, 4096)}
}

var errMailLong = errors.New("yanıt satırı çok uzun")

func (m *mailConn) line() (string, error) {
	var b []byte
	for {
		part, isPrefix, err := m.r.ReadLine()
		if err != nil {
			return "", err
		}
		b = append(b, part...)
		if len(b) > mailLineMax {
			return "", errMailLong
		}
		if !isPrefix {
			return string(b), nil
		}
	}
}

func (m *mailConn) send(s string) error {
	_, err := m.conn.Write([]byte(s + "\r\n"))
	return err
}

func (m mailChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c MailConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	kind := strings.ToLower(m.name())
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag(kind, raw, addr).network(c.Host, c.Port, true)
	defer dg.attach(ctx, &res)

	start := time.Now()
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		dg.failDial(ctx, err)
		return down(describeErr(ctx, err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	} else {
		conn.SetDeadline(time.Now().Add(30 * time.Second))
	}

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
	mc := newMailConn(conn)

	var sess mailSession
	if m.imap {
		sess = &imapSession{mc: mc}
	} else {
		sess = &pop3Session{mc: mc}
	}

	banner, err := sess.greeting()
	dg.banner = banner
	if err != nil {
		dg.fail(ctx, PhaseGreeting, err)
		return down("Karşılama okunamadı: " + describeErr(ctx, err))
	}

	// Yetenek komutunu tanımayan sunucu (açık ret) sorun değil; karşılamadan
	// sonra kopan ya da susan sunucu çalışmıyor demektir.
	capsDown := func(err error) (Result, bool) {
		var rej *mailReject
		if err == nil || errors.As(err, &rej) {
			return Result{}, false
		}
		dg.fail(ctx, PhaseGreeting, err)
		return down("Yetenek listesi okunamadı: " + describeErr(ctx, err)), true
	}
	caps, err := sess.capabilities()
	if r, bad := capsDown(err); bad {
		return r
	}
	if c.Security == "starttls" {
		if err := sess.starttls(); err != nil {
			dg.fail(ctx, PhaseSTARTTLS, err)
			return down("STARTTLS reddedildi: " + truncate(describeErr(ctx, err), 120))
		}
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.fail(ctx, PhaseTLS, err)
			return down(describeErr(ctx, err))
		}
		cert = certInfoFromState(tc.ConnectionState())
		mc = newMailConn(tc)
		sess.reset(mc)
		caps, err = sess.capabilities() // TLS sonrası yetenekler değişebilir
		if r, bad := capsDown(err); bad {
			return r
		}
	}

	out := m.name() + " sunucusu yanıt veriyor"
	if c.Username != "" {
		if err := sess.login(c.Username, c.Password); err != nil {
			var rej *mailReject
			if errors.As(err, &rej) {
				dg.failClass(PhaseAuth, ClassAuth)
				return down("Giriş reddedildi: " + truncate(rej.msg, 120))
			}
			dg.fail(ctx, PhaseAuth, err)
			return down("Giriş yapılamadı: " + describeErr(ctx, err))
		}
		out = m.name() + " girişi tamam"
	} else if caps != "" {
		out = fmt.Sprintf("%s sunucusu yanıt veriyor (%s)", m.name(), truncate(caps, 100))
	}
	sess.quit()
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: out, Cert: cert}
}

// mailReject sunucunun açıkça reddettiği komut (kimlik ya da desteklenmeyen).
type mailReject struct{ msg string }

func (e *mailReject) Error() string { return e.msg }

type mailSession interface {
	greeting() (string, error)
	capabilities() (string, error)
	starttls() error
	login(user, pass string) error
	quit()
	reset(*mailConn)
}

// ---------------------------------------------------------------- IMAP

type imapSession struct {
	mc  *mailConn
	tag int
}

func (s *imapSession) reset(mc *mailConn) { s.mc = mc }

func (s *imapSession) greeting() (string, error) {
	l, err := s.mc.line()
	if err != nil {
		return "", err
	}
	up := strings.ToUpper(l)
	switch {
	case strings.HasPrefix(up, "* OK"), strings.HasPrefix(up, "* PREAUTH"):
		return l, nil
	case strings.HasPrefix(up, "* BYE"):
		return l, &mailReject{msg: strings.TrimSpace(l[5:])}
	}
	return l, fmt.Errorf("beklenmeyen karşılama: %s", truncate(l, 80))
}

// cmd etiketli komutu gönderir, etiketli son yanıta kadar okur; tagged OK
// değilse mailReject döner. Ara '*' satırları döner.
func (s *imapSession) cmd(command string) ([]string, error) {
	s.tag++
	tag := fmt.Sprintf("b%d", s.tag)
	if err := s.mc.send(tag + " " + command); err != nil {
		return nil, err
	}
	var untagged []string
	for i := 0; i < mailLinesMax; i++ {
		l, err := s.mc.line()
		if err != nil {
			return untagged, err
		}
		if rest, ok := strings.CutPrefix(l, tag+" "); ok {
			st, msg, _ := strings.Cut(rest, " ")
			if strings.EqualFold(st, "OK") {
				return untagged, nil
			}
			return untagged, &mailReject{msg: strings.TrimSpace(st + " " + msg)}
		}
		if strings.HasPrefix(l, "* ") {
			untagged = append(untagged, l[2:])
		}
	}
	return untagged, errors.New("yanıt çok uzun")
}

func (s *imapSession) capabilities() (string, error) {
	lines, err := s.cmd("CAPABILITY")
	if err != nil {
		return "", err
	}
	for _, l := range lines {
		if rest, ok := cutPrefixFold(l, "CAPABILITY "); ok {
			return strings.TrimSpace(rest), nil
		}
	}
	return "", nil
}

func (s *imapSession) starttls() error {
	_, err := s.cmd("STARTTLS")
	return err
}

func (s *imapSession) login(user, pass string) error {
	_, err := s.cmd("LOGIN " + imapQuote(user) + " " + imapQuote(pass))
	return err
}

func (s *imapSession) quit() { s.cmd("LOGOUT") }

// imapQuote RFC 3501 tırnaklı dize: \ ve " kaçışlanır (CR/LF Normalize'da red).
func imapQuote(s string) string {
	return `"` + strings.NewReplacer(`\`, `\\`, `"`, `\"`).Replace(s) + `"`
}

func cutPrefixFold(s, p string) (string, bool) {
	if len(s) >= len(p) && strings.EqualFold(s[:len(p)], p) {
		return s[len(p):], true
	}
	return s, false
}

// ---------------------------------------------------------------- POP3

type pop3Session struct{ mc *mailConn }

func (s *pop3Session) reset(mc *mailConn) { s.mc = mc }

// status +OK / -ERR satırını okur.
func (s *pop3Session) status() (string, error) {
	l, err := s.mc.line()
	if err != nil {
		return "", err
	}
	if rest, ok := strings.CutPrefix(l, "+OK"); ok {
		return strings.TrimSpace(rest), nil
	}
	if rest, ok := strings.CutPrefix(l, "-ERR"); ok {
		return "", &mailReject{msg: strings.TrimSpace(firstNonEmpty(strings.TrimSpace(rest), "-ERR"))}
	}
	return "", fmt.Errorf("beklenmeyen yanıt: %s", truncate(l, 80))
}

func (s *pop3Session) cmd(c string) (string, error) {
	if err := s.mc.send(c); err != nil {
		return "", err
	}
	return s.status()
}

func (s *pop3Session) greeting() (string, error) {
	l, err := s.status()
	if err != nil {
		return "", err
	}
	return "+OK " + l, nil
}

func (s *pop3Session) capabilities() (string, error) {
	if _, err := s.cmd("CAPA"); err != nil {
		return "", err // CAPA desteklenmiyor (-ERR) ya da bağlantı hatası
	}
	var caps []string
	for i := 0; i < mailLinesMax; i++ {
		l, err := s.mc.line()
		if err != nil {
			return "", err
		}
		if l == "." {
			return strings.Join(caps, " "), nil
		}
		if f := strings.Fields(l); len(f) > 0 {
			caps = append(caps, f[0])
		}
	}
	return "", errors.New("yanıt çok uzun")
}

func (s *pop3Session) starttls() error {
	_, err := s.cmd("STLS")
	return err
}

func (s *pop3Session) login(user, pass string) error {
	if _, err := s.cmd("USER " + user); err != nil {
		return err
	}
	_, err := s.cmd("PASS " + pass)
	return err
}

func (s *pop3Session) quit() { s.cmd("QUIT") }
