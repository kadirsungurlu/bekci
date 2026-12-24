package check

import (
	"bufio"
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

type sahteOvpnAyar struct {
	pass    string
	state   string
	server  bool
	clients []string
}

// sahteOvpn OpenVPN yönetim arayüzü gibi davranan basit sunucu.
func sahteOvpn(t *testing.T, a sahteOvpnAyar) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				r := bufio.NewReader(c)
				if a.pass != "" {
					c.Write([]byte("ENTER PASSWORD:"))
					l, _ := r.ReadString('\n')
					if strings.TrimSpace(l) != a.pass {
						c.Write([]byte("ENTER PASSWORD:"))
						r.ReadString('\n')
						return
					}
					c.Write([]byte("SUCCESS: password is correct\r\n"))
				}
				c.Write([]byte(">INFO:OpenVPN Management Interface Version 5 -- type 'help' for more info\r\n"))
				for {
					l, err := r.ReadString('\n')
					if err != nil {
						return
					}
					switch strings.TrimSpace(l) {
					case "state":
						c.Write([]byte(">LOG:1700000000,,bildirim\r\n1700000000," + a.state + ",SUCCESS,10.8.0.1,203.0.113.5,1194,,\r\nEND\r\n"))
					case "status 3":
						s := "TITLE\tOpenVPN 2.6.12 x86_64\r\nTIME\tnow\t1700000000\r\n"
						if a.server {
							s += "HEADER\tCLIENT_LIST\tCommon Name\tReal Address\r\n"
							for _, cn := range a.clients {
								s += "CLIENT_LIST\t" + cn + "\t198.51.100.1:5000\r\n"
							}
							s += "HEADER\tROUTING_TABLE\tVirtual Address\r\nGLOBAL_STATS\tMax bcast/mcast queue length\t0\r\n"
						} else {
							s += "TUN/TAP read bytes\t100\r\n"
						}
						c.Write([]byte(s + "END\r\n"))
					case "quit":
						return
					default:
						c.Write([]byte("ERROR: unknown command\r\n"))
					}
				}
			}(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func ovpnRun(t *testing.T, port int, extra string) Result {
	t.Helper()
	raw := json.RawMessage(`{"host":"127.0.0.1","port":` + strconv.Itoa(port) + extra + `}`)
	n, err := openvpnChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return openvpnChecker{}.Check(ctx, n)
}

func TestOpenVPNNormalize(t *testing.T) {
	for _, bad := range []string{`{}`, `{"host":"a","port":70000}`, `{"host":"a","min_clients":5,"max_clients":2}`, `{"host":"a","password":"x\ny"}`, `{"host":"a","min_clients":-1}`} {
		if _, err := (openvpnChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("kabul edilmemeli: %s", bad)
		}
	}
	n, err := openvpnChecker{}.Normalize(json.RawMessage(`{"host":" vpn ","clients":" a , b,a "}`))
	if err != nil {
		t.Fatal(err)
	}
	var c OpenVPNConfig
	json.Unmarshal(n, &c)
	if c.Host != "vpn" || c.Port != 7505 || c.Clients != "a,b" {
		t.Fatalf("beklenmeyen: %+v", c)
	}
}

func TestOpenVPNCheck(t *testing.T) {
	srv := sahteOvpn(t, sahteOvpnAyar{state: "CONNECTED", server: true, clients: []string{"ofis", "ev"}})
	cases := []struct {
		extra string
		up    bool
		msg   string
	}{
		{``, true, "2 bağlı istemci"},
		{`,"min_clients":3`, false, "en az 3"},
		{`,"max_clients":1`, false, "en çok 1"},
		{`,"clients":"ofis,depo"`, false, "bağlı olmayan istemci: depo"},
		{`,"clients":"ev"`, true, "2 bağlı istemci"},
		{`,"password":"gereksiz"`, true, "2 bağlı istemci"},
	}
	for _, tc := range cases {
		r := ovpnRun(t, srv, tc.extra)
		if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
			t.Errorf("%s: %+v", tc.extra, r)
		}
	}

	pass := sahteOvpn(t, sahteOvpnAyar{pass: "gizli", state: "CONNECTED", server: true})
	if r := ovpnRun(t, pass, ``); r.Up || !strings.Contains(r.Message, "parola istiyor") {
		t.Errorf("parolasız: %+v", r)
	}
	if r := ovpnRun(t, pass, `,"password":"yanlis"`); r.Up || !strings.Contains(r.Message, "parolası yanlış") {
		t.Errorf("yanlış parola: %+v", r)
	}
	if r := ovpnRun(t, pass, `,"password":"gizli"`); !r.Up || !strings.Contains(r.Message, "0 bağlı istemci") {
		t.Errorf("doğru parola: %+v", r)
	}

	cli := sahteOvpn(t, sahteOvpnAyar{state: "CONNECTED"})
	if r := ovpnRun(t, cli, ``); !r.Up || !strings.Contains(r.Message, "203.0.113.5") {
		t.Errorf("istemci: %+v", r)
	}
	if r := ovpnRun(t, cli, `,"min_clients":1`); r.Up || !strings.Contains(r.Message, "istemci kipinde") {
		t.Errorf("istemci sınırı: %+v", r)
	}
	rec := sahteOvpn(t, sahteOvpnAyar{state: "RECONNECTING"})
	if r := ovpnRun(t, rec, ``); r.Up || !strings.Contains(r.Message, "RECONNECTING") {
		t.Errorf("yeniden bağlanıyor: %+v", r)
	}
}

// Arayüz doluyken bağlantı kabul edilir ama karşılama gelmez.
func TestOpenVPNMesgul(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
	defer cancel()
	raw := json.RawMessage(`{"host":"127.0.0.1","port":` + strconv.Itoa(ln.Addr().(*net.TCPAddr).Port) + `}`)
	if r := (openvpnChecker{}).Check(ctx, raw); r.Up || !strings.Contains(r.Message, "yanıt vermedi") {
		t.Fatalf("beklenmeyen: %+v", r)
	}
}
