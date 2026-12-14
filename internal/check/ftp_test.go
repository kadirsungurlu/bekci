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

// fakeFTP denetim kanalı taklidi: AUTH TLS (explicit), USER/PASS, MLST.
func fakeFTP(t *testing.T, implicit bool, cert tls.Certificate) int {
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
				tp.PrintfLine("220 fake ftp")
				user := ""
				for {
					line, err := tp.ReadLine()
					if err != nil {
						return
					}
					cmd, arg, _ := strings.Cut(line, " ")
					switch strings.ToUpper(cmd) {
					case "AUTH":
						tp.PrintfLine("234 ok")
						tc := tls.Server(conn, tcfg)
						if tc.Handshake() != nil {
							return
						}
						conn, tp = tc, textproto.NewConn(tc)
					case "USER":
						user = arg
						tp.PrintfLine("331 parola")
					case "PASS":
						if user == "ali" && arg == "gizli" || user == "anonymous" {
							tp.PrintfLine("230 giris")
						} else {
							tp.PrintfLine("530 hatali")
						}
					case "MLST":
						switch arg {
						case "/yedek":
							tp.PrintfLine("250-Listing\r\n type=dir; /yedek\r\n250 End")
						case "/yedek/a.tgz":
							tp.PrintfLine("250-Listing\r\n type=file;size=5; /yedek/a.tgz\r\n250 End")
						default:
							tp.PrintfLine("550 yok")
						}
					case "CWD":
						tp.PrintfLine("550 yok")
					case "QUIT":
						tp.PrintfLine("221 bye")
						return
					default:
						tp.PrintfLine("502 yok")
					}
				}
			}(conn)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func runFTP(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := ftpChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("Normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return ftpChecker{}.Check(ctx, n)
}

func TestFTP(t *testing.T) {
	cert := generateTestCert(t)
	plain := fakeFTP(t, false, cert)
	impl := fakeFTP(t, true, cert)
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"anonim", map[string]any{"host": "127.0.0.1", "port": plain}, true, "FTP girişi tamam"},
		{"parola", map[string]any{"host": "127.0.0.1", "port": plain, "username": "ali", "password": "gizli"}, true, "FTP girişi tamam"},
		{"yanlış parola", map[string]any{"host": "127.0.0.1", "port": plain, "username": "ali", "password": "x"}, false, "Giriş reddedildi (530"},
		{"explicit + klasör", map[string]any{"host": "127.0.0.1", "port": plain, "security": "explicit", "ignore_tls": true, "username": "ali", "password": "gizli", "path": "/yedek"}, true, "klasör var: /yedek"},
		{"explicit doğrulama", map[string]any{"host": "127.0.0.1", "port": plain, "security": "explicit", "username": "ali", "password": "gizli"}, false, ""},
		{"implicit + dosya", map[string]any{"host": "127.0.0.1", "port": impl, "security": "implicit", "ignore_tls": true, "path": "/yedek/a.tgz"}, true, "dosya var: /yedek/a.tgz"},
		{"yol yok", map[string]any{"host": "127.0.0.1", "port": plain, "path": "/yok"}, false, "Yol bulunamadı: /yok"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runFTP(t, tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
			if tc.up && tc.cfg["security"] != nil && r.Cert == nil {
				t.Fatal("TLS sertifikası okunmadı")
			}
		})
	}
}

func TestFTPNormalize(t *testing.T) {
	n, err := ftpChecker{}.Normalize(json.RawMessage(`{"host":"x","security":"implicit"}`))
	if err != nil || !strings.Contains(string(n), `"port":990`) {
		t.Fatalf("implicit varsayılan port: %s %v", n, err)
	}
	for _, bad := range []string{`{"host":""}`, `{"host":"x","security":"ssl"}`, `{"host":"x","path":"/a\r\nDELE b"}`} {
		if _, err := (ftpChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}
