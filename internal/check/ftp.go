package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"fmt"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/netguard"
)

// FTP izleyicisi: karşılama (220), isteğe bağlı TLS (security: none, explicit
// = AUTH TLS, implicit = baştan TLS, genelde 990), USER/PASS girişi.
// path verilirse yalnız denetim kanalında MLST, olmazsa SIZE ya da CWD ile
// varlığı denetlenir. Veri bağlantısı (PASV/LIST) açılmaz: sunucunun
// gösterdiği PASV adresine bağlanmak iç ağa yönlendirme açığı olurdu.
type FTPConfig struct {
	Host      string `json:"host"`
	Port      int    `json:"port"`
	Security  string `json:"security"` // none, explicit, implicit
	IgnoreTLS bool   `json:"ignore_tls"`
	Username  string `json:"username"` // boş = anonymous
	Password  string `json:"password"`
	Path      string `json:"path"` // boş değilse var olmalı
}

var ftpSecurity = map[string]bool{"none": true, "explicit": true, "implicit": true}

type ftpChecker struct{}

func init() { Register("ftp", ftpChecker{}) }

func (ftpChecker) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c FTPConfig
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
	if !ftpSecurity[c.Security] {
		return nil, invalid("Geçersiz güvenlik modu: %s", c.Security)
	}
	if c.Port == 0 {
		c.Port = 21
		if c.Security == "implicit" {
			c.Port = 990
		}
	}
	if c.Port < 1 || c.Port > 65535 {
		return nil, invalid("Port 1-65535 arasında olmalı")
	}
	c.Username = strings.TrimSpace(c.Username)
	c.Path = strings.TrimSpace(c.Path)
	if len(c.Path) > 1024 {
		return nil, invalid("Yol çok uzun")
	}
	if strings.ContainsAny(c.Path+c.Username+c.Password, "\r\n") {
		return nil, invalid("Satır sonu karakteri kullanılamaz")
	}
	return encode(c), nil
}

func (ftpChecker) Target(raw json.RawMessage) string {
	var c FTPConfig
	json.Unmarshal(raw, &c)
	return net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
}

func (ftpChecker) CertExpiryEnabled(raw json.RawMessage) bool {
	var c FTPConfig
	json.Unmarshal(raw, &c)
	return c.Security == "explicit" || c.Security == "implicit"
}

func (ftpChecker) Check(ctx context.Context, raw json.RawMessage) (res Result) {
	var c FTPConfig
	if err := json.Unmarshal(raw, &c); err != nil {
		return down("Ayar okunamadı: " + err.Error())
	}
	addr := net.JoinHostPort(c.Host, strconv.Itoa(c.Port))
	dg := newDiag("ftp", raw, addr).network(c.Host, c.Port, true)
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
	if c.Security == "implicit" {
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.fail(ctx, PhaseTLS, err)
			return down(describeErr(ctx, err))
		}
		cert = certInfoFromState(tc.ConnectionState())
		conn = tc
	}

	tp := textproto.NewConn(conn)
	_, banner, err := tp.ReadResponse(220)
	dg.banner = banner
	if err != nil {
		dg.fail(ctx, PhaseGreeting, err)
		return down("Karşılama okunamadı: " + describeErr(ctx, err))
	}

	if c.Security == "explicit" {
		if _, msg, err := ftpCmd(tp, 234, "AUTH TLS"); err != nil {
			dg.fail(ctx, PhaseSTARTTLS, err)
			return down("AUTH TLS reddedildi: " + truncate(firstNonEmpty(msg, describeErr(ctx, err)), 120))
		}
		tc := tls.Client(conn, tlsCfg)
		if err := tc.HandshakeContext(ctx); err != nil {
			dg.fail(ctx, PhaseTLS, err)
			return down(describeErr(ctx, err))
		}
		cert = certInfoFromState(tc.ConnectionState())
		tp = textproto.NewConn(tc)
	}

	user, pass := c.Username, c.Password
	if user == "" {
		user, pass = "anonymous", "anonymous@"
	}
	code, msg, err := ftpCmd(tp, 0, "USER %s", user)
	if err == nil && code == 331 {
		code, msg, err = ftpCmd(tp, 0, "PASS %s", pass)
	}
	if err != nil {
		dg.fail(ctx, PhaseAuth, err)
		return down("Giriş yapılamadı: " + describeErr(ctx, err))
	}
	if code != 230 && code != 202 {
		dg.failClass(PhaseAuth, ClassAuth)
		return down(fmt.Sprintf("Giriş reddedildi (%d %s)", code, truncate(msg, 120)))
	}

	out := "FTP girişi tamam"
	if c.Path != "" {
		found, dir, err := ftpPathExists(tp, c.Path)
		if err != nil {
			dg.fail(ctx, PhaseQuery, err)
			return down("Yol denetlenemedi: " + describeErr(ctx, err))
		}
		if !found {
			dg.failClass(PhaseQuery, ClassNotFound)
			return down("Yol bulunamadı: " + truncate(c.Path, 120))
		}
		if dir {
			out = "FTP girişi tamam, klasör var: " + truncate(c.Path, 80)
		} else {
			out = "FTP girişi tamam, dosya var: " + truncate(c.Path, 80)
		}
	}
	ftpCmd(tp, 0, "QUIT")
	return Result{Up: true, PingMs: time.Since(start).Milliseconds(), Message: out, Cert: cert}
}

// ftpCmd komutu gönderip yanıtı okur. want > 0 ise kod eşleşmeyince hata döner.
func ftpCmd(tp *textproto.Conn, want int, format string, args ...any) (int, string, error) {
	id, err := tp.Cmd(format, args...)
	if err != nil {
		return 0, "", err
	}
	tp.StartResponse(id)
	defer tp.EndResponse(id)
	code, msg, err := tp.ReadResponse(want)
	if _, ok := err.(*textproto.Error); ok && want == 0 {
		err = nil // kod denetimini çağıran yapar
	}
	return code, msg, err
}

// ftpPathExists denetim kanalıyla varlık denetimi: MLST (RFC 3659), desteklenmezse
// SIZE (dosya), o da olmazsa CWD (klasör; ardından CWD geri alınmaz, oturum kapanır).
func ftpPathExists(tp *textproto.Conn, path string) (found, dir bool, err error) {
	code, msg, err := ftpCmd(tp, 0, "MLST %s", path)
	low := strings.ToLower(msg)
	if err != nil {
		return false, false, err
	}
	switch {
	case code == 250:
		if strings.Contains(low, "type=dir") || strings.Contains(low, "type=cdir") {
			return true, true, nil
		}
		return true, false, nil
	case code == 550:
		// MLST var ama yol yok; bazı sunucular klasörde de 550 verir: CWD ile bak.
	case code >= 500:
		// MLST desteklenmiyor: SIZE ile dosyaya bak.
		code, _, err = ftpCmd(tp, 0, "SIZE %s", path)
		if err != nil {
			return false, false, err
		}
		if code == 213 {
			return true, false, nil
		}
	}
	code, _, err = ftpCmd(tp, 0, "CWD %s", path)
	if err != nil {
		return false, false, err
	}
	if code == 250 {
		return true, true, nil
	}
	return false, false, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}
