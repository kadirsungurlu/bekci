package check

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
)

func gsRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	c, _ := Get("gameserver")
	raw, _ := json.Marshal(cfg)
	n, err := c.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return c.Check(ctx, n)
}

// mcFake sahte Minecraft sunucusu: el sıkışma + durum isteğini okur, JSON döner.
func mcFake(t *testing.T, status string) (string, int) {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func(conn net.Conn) {
				defer conn.Close()
				r := bufio.NewReader(conn)
				for i := 0; i < 2; i++ { // handshake + status request
					l, err := mcReadVarint(r)
					if err != nil {
						return
					}
					r.Discard(int(l))
				}
				var body bytes.Buffer
				mcVarint(&body, 0)
				mcVarint(&body, int32(len(status)))
				body.WriteString(status)
				conn.Write(mcPacket(body.Bytes()))
			}(conn)
		}
	}()
	a := ln.Addr().(*net.TCPAddr)
	return "127.0.0.1", a.Port
}

func TestGameServerMinecraft(t *testing.T) {
	h, p := mcFake(t, `{"version":{"name":"1.21.4","protocol":769},"players":{"max":20,"online":3},"description":{"text":"§aBekci ","extra":[{"text":"Test"}]}}`)
	r := gsRun(t, map[string]any{"protocol": "minecraft", "host": h, "port": p})
	if !r.Up || r.Message != "Bekci Test (1.21.4): 3/20 oyuncu" {
		t.Fatalf("got %+v", r)
	}
	r = gsRun(t, map[string]any{"host": h, "port": p, "min_players": 5})
	if r.Up || !strings.Contains(r.Message, "en az 5") {
		t.Fatalf("min_players: %+v", r)
	}
	h, p = mcFake(t, `{"version":{"name":"x"},"players":{"max":1,"online":0},"description":"düz metin"}`)
	if r := gsRun(t, map[string]any{"host": h, "port": p}); !r.Up || !strings.HasPrefix(r.Message, "düz metin") {
		t.Fatalf("plain desc: %+v", r)
	}
	h, p = mcFake(t, `not json`)
	if r := gsRun(t, map[string]any{"host": h, "port": p}); r.Up || !strings.Contains(r.Message, "okunamadı") {
		t.Fatalf("bad json: %+v", r)
	}
}

// a2sFake sahte A2S sunucusu: challenge=true ise önce meydan okuma ister.
func a2sFake(t *testing.T, challenge bool, drop int) int {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	ch := []byte{1, 2, 3, 4}
	go func() {
		buf := make([]byte, 1500)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if drop > 0 {
				drop--
				continue
			}
			req := buf[:n]
			if !bytes.HasPrefix(req, a2sRequest) {
				continue
			}
			if challenge && !bytes.Equal(req[len(a2sRequest):], ch) {
				pc.WriteTo(append([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'A'}, ch...), from)
				continue
			}
			var b bytes.Buffer
			b.Write([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'I', 17})
			b.WriteString("Bekci CS\x00de_dust2\x00csgo\x00Counter-Strike\x00")
			b.Write([]byte{0xDA, 0x02, 7, 24, 1})
			pc.WriteTo(b.Bytes(), from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func TestGameServerA2S(t *testing.T) {
	for _, tc := range []struct {
		name      string
		challenge bool
		drop      int
	}{{"plain", false, 0}, {"challenge", true, 0}, {"resend", true, 1}} {
		t.Run(tc.name, func(t *testing.T) {
			p := a2sFake(t, tc.challenge, tc.drop)
			r := gsRun(t, map[string]any{"protocol": "a2s", "host": "127.0.0.1", "port": p})
			if !r.Up || r.Message != "Bekci CS (de_dust2): 7/24 oyuncu" {
				t.Fatalf("got %+v", r)
			}
		})
	}
	// yanıt yok: zaman aşımı
	pc, _ := net.ListenPacket("udp", "127.0.0.1:0")
	defer pc.Close()
	c, _ := Get("gameserver")
	raw, _ := c.Normalize(json.RawMessage(`{"protocol":"a2s","host":"127.0.0.1","port":` + strconv.Itoa(pc.LocalAddr().(*net.UDPAddr).Port) + `}`))
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()
	if r := c.Check(ctx, raw); r.Up {
		t.Fatalf("want down: %+v", r)
	}
}

func TestGameServerNormalize(t *testing.T) {
	c, _ := Get("gameserver")
	for _, bad := range []string{`{"host":""}`, `{"host":"a","protocol":"quake"}`, `{"host":"a","port":70000}`, `{"host":"a","min_players":-1}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Fatalf("want error for %s", bad)
		}
	}
	n, _ := c.Normalize(json.RawMessage(`{"host":"a","protocol":"a2s"}`))
	if !strings.Contains(string(n), `"port":27015`) {
		t.Fatalf("default port: %s", n)
	}
	if _, _, err := a2sParse([]byte{0xFF, 0xFF, 0xFF, 0xFF, 'I', 17, 'x'}); err == nil {
		t.Fatal("truncated A2S accepted")
	}
}

func TestGameServerMessagesTranslated(t *testing.T) {
	for _, m := range []string{
		gsMessage(gsInfo{Name: "Bekci CS", Map: "de_dust2", Players: 7, Max: 24}),
		gsMessage(gsInfo{Players: 1, Max: 2}),
		"Oyuncu sayısı 1, en az 5 bekleniyor",
		"Minecraft sunucusu yanıt vermeden bağlantıyı kapattı",
		"A2S yanıtı gelmedi (zaman aşımı)",
	} {
		assertEnglish(t, m)
	}
	if got := i18n.Message(i18n.EN, gsMessage(gsInfo{Name: "Bekci CS", Map: "de_dust2", Players: 7, Max: 24})); got != "Bekci CS (de_dust2): 7/24 players" {
		t.Fatalf("en: %q", got)
	}
}
