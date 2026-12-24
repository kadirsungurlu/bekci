package check

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"net/textproto"
	"strings"
	"testing"
	"time"
)

// fakeMail IMAP ya da POP3 taklidi: STARTTLS/STLS, yetenekler, giriş.
// Geçerli kimlik: ali / gi"zli (IMAP'te tırnak kaçışı denensin diye).
func fakeMail(t *testing.T, imap, implicit bool, cert tls.Certificate) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	tcfg := &tls.Config{Certificates: []tls.Certificate{cert}}
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				if implicit {
					conn = tls.Server(conn, tcfg)
				}
				tp := textproto.NewConn(conn)
				upgrade := func() bool {
					tc := tls.Server(conn, tcfg)
					if tc.Handshake() != nil {
						return false
					}
					conn, tp = tc, textproto.NewConn(tc)
					return true
				}
				if imap {
					tp.PrintfLine("* OK sahte IMAP hazir")
				} else {
					tp.PrintfLine("+OK sahte POP3 hazir")
				}
				user := ""
				for {
					line, err := tp.ReadLine()
					if err != nil {
						return
					}
					if imap {
						tag, rest, _ := strings.Cut(line, " ")
						cmd, arg, _ := strings.Cut(rest, " ")
						switch strings.ToUpper(cmd) {
						case "CAPABILITY":
							tp.PrintfLine("* CAPABILITY IMAP4rev1 STARTTLS AUTH=PLAIN")
							tp.PrintfLine("%s OK bitti", tag)
						case "STARTTLS":
							tp.PrintfLine("%s OK basla", tag)
							if !upgrade() {
								return
							}
						case "LOGIN":
							if arg == `"ali" "gi\"zli"` {
								tp.PrintfLine("%s OK giris", tag)
							} else {
								tp.PrintfLine("%s NO [AUTHENTICATIONFAILED] hatali", tag)
							}
						case "LOGOUT":
							tp.PrintfLine("* BYE")
							tp.PrintfLine("%s OK", tag)
							return
						default:
							tp.PrintfLine("%s BAD yok", tag)
						}
						continue
					}
					cmd, arg, _ := strings.Cut(line, " ")
					switch strings.ToUpper(cmd) {
					case "CAPA":
						tp.PrintfLine("+OK liste\r\nTOP\r\nUSER\r\nSTLS\r\n.")
					case "STLS":
						tp.PrintfLine("+OK basla")
						if !upgrade() {
							return
						}
					case "USER":
						user = arg
						tp.PrintfLine("+OK")
					case "PASS":
						if user == "ali" && arg == `gi"zli` {
							tp.PrintfLine("+OK giris")
						} else {
							tp.PrintfLine("-ERR [AUTH] hatali")
						}
					case "QUIT":
						tp.PrintfLine("+OK bye")
						return
					default:
						tp.PrintfLine("-ERR yok")
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func runMail(t *testing.T, imap bool, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	ch := mailChecker{imap: imap}
	n, err := ch.Normalize(raw)
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return ch.Check(ctx, n)
}

// Karşılamadan sonra kopan sunucu düşer, yetenek komutunu tanımayan düşmez.
func TestMailYetenekHatasi(t *testing.T) {
	for _, imap := range []bool{true, false} {
		for _, kopan := range []bool{true, false} {
			port := serve(t, func(tp *textproto.Conn) {
				if imap {
					tp.PrintfLine("* OK hazir")
				} else {
					tp.PrintfLine("+OK hazir")
				}
				l, err := tp.ReadLine()
				if err != nil || kopan {
					return
				}
				tag, _, _ := strings.Cut(l, " ")
				if imap {
					tp.PrintfLine("%s BAD bilinmiyor", tag)
				} else {
					tp.PrintfLine("-ERR bilinmiyor")
				}
				tp.ReadLine()
			})
			r := runMail(t, imap, map[string]any{"host": "127.0.0.1", "port": port, "security": "none"})
			if r.Up == kopan || kopan && !strings.Contains(r.Message, "Yetenek listesi okunamadı") {
				t.Errorf("imap=%v kopan=%v: up=%v msg=%q", imap, kopan, r.Up, r.Message)
			}
		}
	}
}

func TestIMAPPOP3(t *testing.T) {
	cert := generateTestCert(t)
	for _, imap := range []bool{true, false} {
		name := map[bool]string{true: "IMAP", false: "POP3"}[imap]
		plain := fakeMail(t, imap, false, cert)
		impl := fakeMail(t, imap, true, cert)
		cases := []struct {
			name string
			cfg  map[string]any
			up   bool
			msg  string
		}{
			{"düz", map[string]any{"host": "127.0.0.1", "port": plain, "security": "none"}, true, name + " sunucusu yanıt veriyor ("},
			{"starttls + giriş", map[string]any{"host": "127.0.0.1", "port": plain, "security": "starttls", "ignore_tls": true, "username": "ali", "password": `gi"zli`}, true, name + " girişi tamam"},
			{"starttls doğrulama", map[string]any{"host": "127.0.0.1", "port": plain, "security": "starttls"}, false, ""},
			{"tls + giriş", map[string]any{"host": "127.0.0.1", "port": impl, "security": "tls", "ignore_tls": true, "username": "ali", "password": `gi"zli`}, true, name + " girişi tamam"},
			{"yanlış parola", map[string]any{"host": "127.0.0.1", "port": plain, "security": "none", "username": "ali", "password": "x"}, false, "Giriş reddedildi: "},
		}
		for _, tc := range cases {
			t.Run(name+"/"+tc.name, func(t *testing.T) {
				r := runMail(t, imap, tc.cfg)
				if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
					t.Fatalf("up=%v msg=%q", r.Up, r.Message)
				}
				if tc.up && tc.cfg["security"] != "none" && r.Cert == nil {
					t.Fatal("TLS sertifikası okunmadı")
				}
			})
		}
	}
}

func TestMailNormalize(t *testing.T) {
	for imap, want := range map[bool]map[string]string{
		true:  {"": `"port":993`, "starttls": `"port":143`},
		false: {"": `"port":995`, "none": `"port":110`},
	} {
		for sec, port := range want {
			n, err := mailChecker{imap: imap}.Normalize(json.RawMessage(`{"host":"x","security":"` + sec + `"}`))
			if err != nil || !strings.Contains(string(n), port) {
				t.Errorf("imap=%v sec=%q: %s %v", imap, sec, n, err)
			}
		}
	}
	for _, bad := range []string{`{"host":""}`, `{"host":"x","security":"ssl"}`, `{"host":"x","username":"a","password":"b\r\nDELE 1"}`} {
		if _, err := (mailChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}
