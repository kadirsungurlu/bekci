package kanal

import (
	"bufio"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// smtpLoginSunucu STARTTLS sonrası yalnız verilen AUTH yollarını sunan ve tam
// alan adı olmayan EHLO'yu reddeden (Postfix reject_non_fqdn_helo_hostname)
// sahte SMTP sunucusu. Teslim edilen iletiler kanala yazılır.
func smtpLoginSunucu(t *testing.T, yollar, user, pass string) (int, <-chan string) {
	t.Helper()
	h := httptest.NewTLSServer(nil)
	cert := h.TLS.Certificates[0]
	havuz := x509.NewCertPool()
	havuz.AddCert(h.Certificate())
	h.Close()
	eski := mailRootCAs
	mailRootCAs = havuz
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close(); mailRootCAs = eski })
	teslim := make(chan string, 4)
	b64 := func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) }
	oturum := func(c net.Conn) {
		defer func() { c.Close() }()
		c.SetDeadline(time.Now().Add(10 * time.Second))
		r := bufio.NewReader(c)
		yaz := func(s string) { fmt.Fprintf(c, "%s\r\n", s) }
		oku := func() string { s, _ := r.ReadString('\n'); return strings.TrimRight(s, "\r\n") }
		sifreli, girdi := false, false
		yaz("220 sahte ESMTP")
		for {
			satir := oku()
			ust := strings.ToUpper(satir)
			switch {
			case satir == "":
				return
			case strings.HasPrefix(ust, "EHLO "):
				if !strings.Contains(satir, ".") {
					yaz("504 5.5.2 need fully-qualified hostname")
				} else if sifreli {
					yaz("250-sahte\r\n250 AUTH " + yollar)
				} else {
					yaz("250-sahte\r\n250 STARTTLS")
				}
			case ust == "STARTTLS":
				yaz("220 go")
				c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{cert}})
				r = bufio.NewReader(c)
				sifreli = true
			case ust == "AUTH LOGIN" && strings.Contains(yollar, "LOGIN"):
				yaz("334 " + b64("Username:"))
				u := oku()
				yaz("334 " + b64("Password:"))
				p := oku()
				if girdi = u == b64(user) && p == b64(pass); girdi {
					yaz("235 ok")
				} else {
					yaz("535 5.7.8 authentication failed")
				}
			case strings.HasPrefix(ust, "AUTH PLAIN ") && strings.Contains(yollar, "PLAIN"):
				if girdi = satir[11:] == b64("\x00"+user+"\x00"+pass); girdi {
					yaz("235 ok")
				} else {
					yaz("535 5.7.8 authentication failed")
				}
			case strings.HasPrefix(ust, "AUTH"):
				yaz("535 5.7.8 no mechanism available")
			case strings.HasPrefix(ust, "MAIL"), strings.HasPrefix(ust, "RCPT"):
				if girdi {
					yaz("250 ok")
				} else {
					yaz("530 5.7.0 authentication required")
				}
			case ust == "DATA":
				yaz("354 go")
				var b strings.Builder
				for {
					s, err := r.ReadString('\n')
					if err != nil {
						return
					}
					if s == ".\r\n" {
						break
					}
					b.WriteString(s)
				}
				teslim <- b.String()
				yaz("250 ok")
			case ust == "QUIT":
				yaz("221 bye")
				return
			default:
				yaz("250 ok")
			}
		}
	}
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go oturum(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, teslim
}

// Exchange ve Microsoft 365 PLAIN sunmaz, yalnız LOGIN sunar.
func TestEmailAuthYollari(t *testing.T) {
	for _, yollar := range []string{"LOGIN XOAUTH2", "PLAIN", "PLAIN LOGIN"} {
		t.Run(yollar, func(t *testing.T) {
			port, teslim := smtpLoginSunucu(t, yollar, "ali", `g:i"z`)
			ayar := func(pass string) json.RawMessage {
				b, _ := json.Marshal(emailConfig{Host: "127.0.0.1", Port: port, Security: "starttls",
					Username: "ali", Password: pass, From: "Bekci <bekci@ornek.com>", To: "b@ornek.com"})
				return b
			}
			ctx, iptal := context.WithTimeout(context.Background(), 8*time.Second)
			defer iptal()
			if err := SendMail(ctx, ayar(`g:i"z`), "b@ornek.com", "Deneme", "gövde", ""); err != nil {
				t.Fatal(err)
			}
			if ileti := <-teslim; !strings.Contains(ileti, "Subject: Deneme") {
				t.Errorf("ileti: %q", ileti)
			}
			err := SendMail(ctx, ayar("yanlis"), "b@ornek.com", "Deneme", "gövde", "")
			if err == nil || !strings.HasPrefix(err.Error(), "kimlik doğrulama: 535") {
				t.Errorf("yanlış parola: %v", err)
			}
		})
	}
}
