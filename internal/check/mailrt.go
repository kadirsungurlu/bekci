package check

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/mail"
	"net/smtp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// MailRTConfig e-posta gidiş-dönüş denetimi (ÜRÜN-50): SMTP ile bir deneme
// iletisi gönderir, IMAP posta kutusunda konusundan bulur ve siler. Ölçülen
// süre gönderim başlangıcından iletinin kutuda görünmesine kadardır.
type MailRTConfig struct {
	SMTPHost     string `json:"smtp_host"`
	SMTPPort     int    `json:"smtp_port"`
	SMTPSecurity string `json:"smtp_security"` // none, starttls, tls
	SMTPUser     string `json:"smtp_user"`
	SMTPPassword string `json:"smtp_password"`
	From         string `json:"from"`
	To           string `json:"to"`
	IMAPHost     string `json:"imap_host"`
	IMAPPort     int    `json:"imap_port"`
	IMAPSecurity string `json:"imap_security"`
	IMAPUser     string `json:"imap_user"`
	IMAPPassword string `json:"imap_password"`
	Folder       string `json:"folder"`
	IgnoreTLS    bool   `json:"ignore_tls"`
}

// MailRTMinInterval gidiş-dönüş denetiminin en kısa aralığı: her denetim bir
// ileti gönderir; sık gönderim alıcı sunucuda istenmeyen posta sayılabilir.
const MailRTMinInterval = 300

// mailRTSubject deneme iletisinin konu öneki; ardından ayar kimliği ve tek
// kullanımlık belirteç gelir. Arama ve temizlik bu önekle yapılır.
const mailRTSubject = "Bekci gidis-donus"

// mailRTPoll posta kutusunun yeniden aranma aralığının üst sınırı; ilk aramalar
// daha sıktır (mailRTFirst, her turda iki katı) ki ölçülen süre gerçeğe yakın olsun.
var mailRTPoll = 3 * time.Second

const mailRTFirst = 200 * time.Millisecond

type mailRTChecker struct{}

func init() { Register("mailrt", mailRTChecker{}) }

func (mailRTChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c MailRTConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.SMTPHost = strings.TrimSpace(c.SMTPHost)
	c.IMAPHost = strings.TrimSpace(c.IMAPHost)
	c.From = strings.TrimSpace(c.From)
	c.To = strings.TrimSpace(c.To)
	c.SMTPUser = strings.TrimSpace(c.SMTPUser)
	c.IMAPUser = strings.TrimSpace(c.IMAPUser)
	c.Folder = strings.TrimSpace(c.Folder)
	if c.SMTPHost == "" || c.IMAPHost == "" {
		return nil, invalid("SMTP ve IMAP sunucu adresi gerekli")
	}
	if c.SMTPPort == 0 {
		c.SMTPPort = 587
	}
	if c.IMAPPort == 0 {
		c.IMAPPort = 993
	}
	if c.SMTPPort < 1 || c.SMTPPort > 65535 || c.IMAPPort < 1 || c.IMAPPort > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.SMTPSecurity = strings.ToLower(strings.TrimSpace(c.SMTPSecurity))
	if c.SMTPSecurity == "" {
		c.SMTPSecurity = "starttls"
	}
	c.IMAPSecurity = strings.ToLower(strings.TrimSpace(c.IMAPSecurity))
	if c.IMAPSecurity == "" {
		c.IMAPSecurity = "tls"
	}
	if !mailSecurity[c.SMTPSecurity] || !mailSecurity[c.IMAPSecurity] {
		return nil, invalid("Geçersiz güvenlik modu")
	}
	for _, a := range []string{c.From, c.To} {
		if a == "" {
			return nil, invalid("Gönderen ve alıcı adresi gerekli")
		}
		if p, err := mail.ParseAddress(a); err != nil || p.Name != "" || p.Address != a {
			return nil, invalid("Geçersiz e-posta adresi: %s", a)
		}
	}
	if c.IMAPUser == "" || c.IMAPPassword == "" {
		return nil, invalid("IMAP kullanıcı adı ve parolası gerekli")
	}
	if c.SMTPUser != "" && c.SMTPSecurity == "none" {
		return nil, invalid("SMTP parolası şifresiz bağlantıda gönderilmez; STARTTLS ya da TLS seçin")
	}
	if c.Folder == "" {
		c.Folder = "INBOX"
	}
	for _, s := range []string{c.SMTPUser, c.SMTPPassword, c.IMAPUser, c.IMAPPassword, c.Folder} {
		if strings.ContainsAny(s, "\r\n\x00") {
			return nil, invalid("Alanlarda satır sonu kullanılamaz")
		}
	}
	return encode(c), nil
}

func (mailRTChecker) Target(raw json.RawMessage) string {
	var c MailRTConfig
	json.Unmarshal(raw, &c)
	return c.From + " -> " + c.To
}

func (mailRTChecker) CertExpiryEnabled(json.RawMessage) bool { return false }

// mailRTKey ayara özgü kısa kimlik: aynı kutuyu paylaşan başka bir izleyicinin
// iletisi bulunmaz ve silinmez.
func mailRTKey(c MailRTConfig) string {
	h := sha256.Sum256([]byte(c.From + "\x00" + c.To + "\x00" + c.IMAPHost + "\x00" + c.IMAPUser + "\x00" + c.Folder))
	return hex.EncodeToString(h[:4])
}

func (mailRTChecker) Check(ctx context.Context, raw json.RawMessage) Result {
	var c MailRTConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
	}
	var tok [8]byte
	rand.Read(tok[:])
	prefix := mailRTSubject + " " + mailRTKey(c)
	subject := prefix + " " + hex.EncodeToString(tok[:])

	start := time.Now()
	// IMAP oturumu önce açılır: kimlik hatası ileti göndermeden görülür.
	sess, closeIMAP, err := mailRTIMAP(ctx, c)
	if err != nil {
		return down(err.Error())
	}
	defer closeIMAP()

	if err := mailRTSend(ctx, c, subject); err != nil {
		return down(err.Error())
	}
	sent := time.Now()

	wait := min(mailRTFirst, mailRTPoll)
	for {
		uids, err := mailRTSearch(sess, subject)
		if err != nil {
			return down("IMAP araması başarısız: " + describeErr(ctx, err))
		}
		if len(uids) > 0 {
			arrived := time.Since(start)
			mailRTDelete(sess, uids)
			mailRTCleanup(sess, prefix)
			return Result{Up: true, PingMs: arrived.Milliseconds(),
				Message: fmt.Sprintf("İleti %s sn'de ulaştı", strconv.FormatFloat(arrived.Seconds(), 'f', 1, 64))}
		}
		select {
		case <-ctx.Done():
			return down(fmt.Sprintf("İleti %d sn içinde posta kutusuna ulaşmadı", int(time.Since(sent).Seconds())))
		case <-time.After(wait):
		}
		wait = min(2*wait, mailRTPoll)
	}
}

// mailRTIMAP IMAP'a bağlanır, giriş yapar ve klasörü seçer.
func mailRTIMAP(ctx context.Context, c MailRTConfig) (*imapSession, func(), error) {
	addr := net.JoinHostPort(c.IMAPHost, strconv.Itoa(c.IMAPPort))
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return nil, nil, errors.New("IMAP: " + describeErr(ctx, err))
	}
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	fail := func(msg string) (*imapSession, func(), error) {
		conn.Close()
		return nil, nil, errors.New(msg)
	}
	tlsCfg := &tls.Config{ServerName: c.IMAPHost, InsecureSkipVerify: c.IgnoreTLS}
	if c.IMAPSecurity == "tls" {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			return fail("IMAP: " + describeErr(ctx, err))
		}
		conn = tc
	}
	sess := &imapSession{mc: newMailConn(conn)}
	if _, err := sess.greeting(); err != nil {
		return fail("IMAP karşılama okunamadı: " + describeErr(ctx, err))
	}
	if c.IMAPSecurity == "starttls" {
		if err := sess.starttls(); err != nil {
			return fail("IMAP STARTTLS reddedildi: " + truncate(describeErr(ctx, err), 120))
		}
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			return fail("IMAP: " + describeErr(ctx, err))
		}
		conn = tc
		sess.reset(newMailConn(tc))
	}
	if err := sess.login(c.IMAPUser, c.IMAPPassword); err != nil {
		var rej *mailReject
		if errors.As(err, &rej) {
			return fail("IMAP girişi reddedildi: " + truncate(rej.msg, 120))
		}
		return fail("IMAP girişi yapılamadı: " + describeErr(ctx, err))
	}
	if _, err := sess.cmd("SELECT " + imapQuote(c.Folder)); err != nil {
		return fail("IMAP klasörü açılamadı: " + truncate(err.Error(), 120))
	}
	return sess, func() { sess.quit(); conn.Close() }, nil
}

// mailRTSearch konuya göre UID arar; NOOP yeni gelenleri görünür kılar.
func mailRTSearch(sess *imapSession, subject string) ([]string, error) {
	if _, err := sess.cmd("NOOP"); err != nil {
		return nil, err
	}
	lines, err := sess.cmd("UID SEARCH SUBJECT " + imapQuote(subject))
	if err != nil {
		return nil, err
	}
	return imapSearchUIDs(lines), nil
}

// imapSearchUIDs "* SEARCH 1 2 3" satırlarından UID'leri çıkarır.
func imapSearchUIDs(lines []string) []string {
	var out []string
	for _, l := range lines {
		rest, ok := cutPrefixFold(l, "SEARCH")
		if !ok {
			continue
		}
		for _, f := range strings.Fields(rest) {
			if _, err := strconv.ParseUint(f, 10, 32); err == nil {
				out = append(out, f)
			}
		}
	}
	return out
}

func mailRTDelete(sess *imapSession, uids []string) {
	if len(uids) == 0 {
		return
	}
	if len(uids) > 100 {
		uids = uids[:100]
	}
	if _, err := sess.cmd("UID STORE " + strings.Join(uids, ",") + ` +FLAGS.SILENT (\Deleted)`); err == nil {
		sess.cmd("EXPUNGE")
	}
}

// mailRTCleanup önceki turlardan geç gelip kalmış iletileri siler. Yalnız
// dünden eski olanlar: başka bir konumdan aynı anda süren denetimin iletisine
// dokunulmaz (IMAP BEFORE gün çözünürlüklüdür).
func mailRTCleanup(sess *imapSession, prefix string) {
	day := time.Now().AddDate(0, 0, -1).Format("2-Jan-2006")
	lines, err := sess.cmd("UID SEARCH BEFORE " + day + " SUBJECT " + imapQuote(prefix))
	if err == nil {
		mailRTDelete(sess, imapSearchUIDs(lines))
	}
}

// mailRTHelo EHLO adı: bazı sunucular tam alan adı olmayan EHLO'yu reddeder,
// bu yüzden gönderenin alan adı kullanılır.
func mailRTHelo(from string) string {
	if d := from[strings.LastIndexByte(from, '@')+1:]; strings.Contains(d, ".") {
		return d
	}
	return "bekci"
}

// mailRTAuth PLAIN, sunucu onu sunmayıp LOGIN sunuyorsa (Exchange, Microsoft
// 365) LOGIN ile girer. Parola yalnız TLS üstünden gider.
type mailRTAuth struct {
	user, pass, host string
	step             int
	plain            smtp.Auth
}

func (a *mailRTAuth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	has := func(m string) bool {
		return slices.ContainsFunc(s.Auth, func(x string) bool { return strings.EqualFold(x, m) })
	}
	if has("PLAIN") || !has("LOGIN") {
		a.plain = smtp.PlainAuth("", a.user, a.pass, a.host)
		return a.plain.Start(s)
	}
	if !s.TLS {
		return "", nil, errors.New("unencrypted connection")
	}
	return "LOGIN", nil, nil
}

// Next LOGIN: sunucu önce kullanıcı adını, sonra parolayı sorar.
func (a *mailRTAuth) Next(fromServer []byte, more bool) ([]byte, error) {
	if a.plain != nil {
		return a.plain.Next(fromServer, more)
	}
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.user), nil
	case 2:
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected server challenge")
}

// mailRTSend deneme iletisini SMTP ile gönderir.
func mailRTSend(ctx context.Context, c MailRTConfig, subject string) error {
	addr := net.JoinHostPort(c.SMTPHost, strconv.Itoa(c.SMTPPort))
	conn, err := netguard.DialContext(ctx, "tcp", addr)
	if err != nil {
		return errors.New("SMTP: " + describeErr(ctx, err))
	}
	defer conn.Close()
	if dl, ok := ctx.Deadline(); ok {
		conn.SetDeadline(dl)
	}
	tlsCfg := &tls.Config{ServerName: c.SMTPHost, InsecureSkipVerify: c.IgnoreTLS}
	if c.SMTPSecurity == "tls" {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			return errors.New("SMTP: " + describeErr(ctx, err))
		}
		conn = tc
	}
	cl, err := smtp.NewClient(conn, c.SMTPHost)
	if err != nil {
		return errors.New("SMTP karşılama okunamadı: " + describeErr(ctx, err))
	}
	defer cl.Close()
	if err := cl.Hello(mailRTHelo(c.From)); err != nil {
		return errors.New("SMTP EHLO başarısız: " + truncate(err.Error(), 120))
	}
	if c.SMTPSecurity == "starttls" {
		if err := cl.StartTLS(tlsCfg); err != nil {
			return errors.New("SMTP STARTTLS başarısız: " + truncate(describeErr(ctx, err), 120))
		}
	}
	if c.SMTPUser != "" {
		if err := cl.Auth(&mailRTAuth{user: c.SMTPUser, pass: c.SMTPPassword, host: c.SMTPHost}); err != nil {
			return errors.New("SMTP girişi reddedildi: " + truncate(err.Error(), 120))
		}
	}
	if err := cl.Mail(c.From); err != nil {
		return errors.New("SMTP gönderen reddedildi: " + truncate(err.Error(), 120))
	}
	if err := cl.Rcpt(c.To); err != nil {
		return errors.New("SMTP alıcı reddedildi: " + truncate(err.Error(), 120))
	}
	w, err := cl.Data()
	if err != nil {
		return errors.New("SMTP DATA reddedildi: " + truncate(err.Error(), 120))
	}
	now := time.Now()
	domain := c.From[strings.LastIndexByte(c.From, '@')+1:]
	msg := "From: <" + c.From + ">\r\n" +
		"To: <" + c.To + ">\r\n" +
		"Subject: " + subject + "\r\n" +
		"Date: " + now.Format(time.RFC1123Z) + "\r\n" +
		"Message-ID: <" + strconv.FormatInt(now.UnixNano(), 36) + ".bekci@" + domain + ">\r\n" +
		"Auto-Submitted: auto-generated\r\n" +
		"X-Bekci: round-trip\r\n" +
		"MIME-Version: 1.0\r\n" +
		"Content-Type: text/plain; charset=utf-8\r\n\r\n" +
		"Bekci e-posta gidis-donus denetimi. Bu ileti otomatik silinir.\r\n" +
		"Bekci mail round-trip check. This message is deleted automatically.\r\n"
	if _, err := w.Write([]byte(msg)); err != nil {
		return errors.New("SMTP: " + describeErr(ctx, err))
	}
	if err := w.Close(); err != nil {
		return errors.New("SMTP iletiyi kabul etmedi: " + truncate(err.Error(), 120))
	}
	cl.Quit()
	return nil
}
