package check

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func runKind(t *testing.T, kind string, cfg map[string]any, timeout time.Duration) Result {
	t.Helper()
	c, _ := Get(kind)
	raw, _ := json.Marshal(cfg)
	n, err := c.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	return c.Check(ctx, n)
}

// udpServer yerel UDP sunucusu; reply nil ise yanıt vermez.
func udpServer(t *testing.T, reply func(req []byte) [][]byte) int {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 65535)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if reply == nil {
				continue
			}
			for _, r := range reply(append([]byte(nil), buf[:n]...)) {
				pc.WriteTo(r, from)
			}
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func closedUDPPort(t *testing.T) int {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	p := pc.LocalAddr().(*net.UDPAddr).Port
	pc.Close()
	return p
}

func TestUDPCheck(t *testing.T) {
	echo := udpServer(t, func(req []byte) [][]byte { return [][]byte{[]byte("junk"), append([]byte("pong:"), req...)} })
	silent := udpServer(t, nil)
	closed := closedUDPPort(t)
	f := false
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"any reply", map[string]any{"host": "127.0.0.1", "port": echo, "send": "ping"}, true, "UDP yanıtı alındı"},
		{"expect", map[string]any{"host": "127.0.0.1", "port": echo, "send": "ping", "expect": "pong:ping"}, true, "UDP yanıtı alındı"},
		{"hex", map[string]any{"host": "127.0.0.1", "port": echo, "send": "41 42", "send_hex": true, "expect": "pong:AB"}, true, ""},
		{"expect miss", map[string]any{"host": "127.0.0.1", "port": echo, "send": "ping", "expect": "nope"}, false, ""},
		{"silent want", map[string]any{"host": "127.0.0.1", "port": silent}, false, ""},
		{"silent ok", map[string]any{"host": "127.0.0.1", "port": silent, "expect_reply": f}, true, "açık ya da süzülmüş"},
		{"closed", map[string]any{"host": "127.0.0.1", "port": closed}, false, "UDP port kapalı"},
		{"closed silent", map[string]any{"host": "127.0.0.1", "port": closed, "expect_reply": f}, false, "UDP port kapalı"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runKind(t, "udp", tc.cfg, 1500*time.Millisecond)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
			assertEnglish(t, r.Message)
		})
	}
}

func TestUDPNormalize(t *testing.T) {
	bad := []map[string]any{
		{"host": "", "port": 53},
		{"host": "a", "port": 0},
		{"host": "a", "port": 53, "send": "zz", "send_hex": true},
		{"host": "a", "port": 53, "send": strings.Repeat("x", 1025)},
	}
	for _, cfg := range bad {
		raw, _ := json.Marshal(cfg)
		if _, err := (udpChecker{}).Normalize(raw); err == nil {
			t.Errorf("geçmeliydi değil: %v", cfg)
		} else if en := i18n.Error(i18n.EN, err.Error()); trLetters.MatchString(en) {
			t.Errorf("çevrilemedi: %q", en)
		}
	}
	// expect doluysa expect_reply=false yok sayılır
	raw, _ := json.Marshal(map[string]any{"host": "a", "port": 53, "expect": "x", "expect_reply": false})
	n, _ := (udpChecker{}).Normalize(raw)
	var c UDPConfig
	json.Unmarshal(n, &c)
	if !c.wantReply() {
		t.Fatal("expect varken yanıt beklenmeli")
	}
}

func sipReply(req string, code int, reason string, extra string) []byte {
	br := bufio.NewReader(strings.NewReader(req))
	var callID, via string
	for {
		l, err := br.ReadString('\n')
		if err != nil {
			break
		}
		l = strings.TrimRight(l, "\r\n")
		if v, ok := strings.CutPrefix(l, "Call-ID: "); ok {
			callID = v
		}
		if v, ok := strings.CutPrefix(l, "Via: "); ok {
			via = v
		}
	}
	return []byte(fmt.Sprintf("SIP/2.0 %d %s\r\nVia: %s\r\ni: %s\r\nCSeq: 1 OPTIONS\r\nServer: Asterisk PBX 20\r\n%sContent-Length: 0\r\n\r\n", code, reason, via, callID, extra))
}

func TestSIPCheckUDP(t *testing.T) {
	srv := func(code int, reason string) int {
		return udpServer(t, func(req []byte) [][]byte {
			wrong := strings.Replace(string(sipReply(string(req), 200, "OK", "")), "@bekci", "@baska", 1)
			return [][]byte{[]byte(wrong), sipReply(string(req), 100, "Trying", ""), sipReply(string(req), code, reason, "")}
		})
	}
	ok, unavail, nf := srv(200, "OK"), srv(503, "Service Unavailable"), srv(404, "Not Found")
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"200", map[string]any{"host": "127.0.0.1", "port": ok}, true, "SIP 200 OK (Asterisk PBX 20)"},
		{"503", map[string]any{"host": "127.0.0.1", "port": unavail}, false, "SIP 503"},
		{"404", map[string]any{"host": "127.0.0.1", "port": nf}, true, "SIP 404"},
		{"404 only2xx", map[string]any{"host": "127.0.0.1", "port": nf, "only_2xx": true}, false, "SIP 404"},
		{"silent", map[string]any{"host": "127.0.0.1", "port": udpServer(t, nil)}, false, ""},
		{"closed", map[string]any{"host": "127.0.0.1", "port": closedUDPPort(t)}, false, "reddedildi"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := runKind(t, "sip", tc.cfg, 1500*time.Millisecond)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
			assertEnglish(t, r.Message)
		})
	}
}

func TestSIPCheckTCP(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func(c net.Conn) {
				defer c.Close()
				br := bufio.NewReader(c)
				var req strings.Builder
				for {
					l, err := br.ReadString('\n')
					if err != nil {
						return
					}
					req.WriteString(l)
					if l == "\r\n" {
						break
					}
				}
				if !strings.HasPrefix(req.String(), "OPTIONS sip:127.0.0.1:") || !strings.Contains(req.String(), "Via: SIP/2.0/TCP ") {
					c.Write([]byte("HTTP/1.1 400 Bad\r\n\r\n"))
					return
				}
				c.Write(sipReply(req.String(), 180, "Ringing", ""))
				c.Write(sipReply(req.String(), 200, "OK", ""))
			}(c)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	r := runKind(t, "sip", map[string]any{"host": "127.0.0.1", "port": port, "transport": "tcp"}, 2*time.Second)
	if !r.Up || !strings.HasPrefix(r.Message, "SIP 200 OK") {
		t.Fatalf("up=%v msg=%q", r.Up, r.Message)
	}
	// SIP olmayan TCP hizmeti
	hl, _ := net.Listen("tcp", "127.0.0.1:0")
	defer hl.Close()
	go func() {
		c, err := hl.Accept()
		if err == nil {
			c.Write([]byte("SSH-2.0-OpenSSH\r\n\r\n"))
			time.Sleep(100 * time.Millisecond)
			c.Close()
		}
	}()
	r = runKind(t, "sip", map[string]any{"host": "127.0.0.1", "port": hl.Addr().(*net.TCPAddr).Port, "transport": "tcp"}, 2*time.Second)
	if r.Up || !strings.Contains(r.Message, "SIP yanıtı değil") {
		t.Fatalf("up=%v msg=%q", r.Up, r.Message)
	}
	assertEnglish(t, r.Message)
}

func TestSIPNormalize(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{"host": "pbx", "transport": "tls"})
	n, err := (sipChecker{}).Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	var c SIPConfig
	json.Unmarshal(n, &c)
	if c.Port != 5061 {
		t.Fatalf("port %d", c.Port)
	}
	raw, _ = json.Marshal(map[string]any{"host": "pbx", "transport": "ws"})
	if _, err := (sipChecker{}).Normalize(raw); err == nil {
		t.Fatal("ws reddedilmeliydi")
	}
}

// İlk paketi yutan sunucu: aynı istek (Call-ID, branch) yinelenmeli.
func TestSIPUDPYineleme(t *testing.T) {
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer pc.Close()
	ayni := make(chan bool, 1)
	go func() {
		buf := make([]byte, 4096)
		n, _, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		ilk := string(buf[:n])
		n, from, err := pc.ReadFrom(buf)
		if err != nil {
			return
		}
		ayni <- string(buf[:n]) == ilk
		pc.WriteTo(sipReply(string(buf[:n]), 200, "OK", ""), from)
	}()
	raw, err := sipChecker{}.Normalize(json.RawMessage(fmt.Sprintf(`{"host":"127.0.0.1","port":%d}`, pc.LocalAddr().(*net.UDPAddr).Port)))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if r := (sipChecker{}).Check(ctx, raw); !r.Up {
		t.Fatalf("yinelenen istek yanıtlandı ama down: %q", r.Message)
	}
	if !<-ayni {
		t.Fatal("yinelenen istek ilkiyle aynı değil")
	}
}
