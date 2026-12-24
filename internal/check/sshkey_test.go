package check

import (
	"context"
	"crypto/ecdsa"
	"crypto/ed25519"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/rsa"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

func runSSH(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	c, _ := Get("ssh")
	raw, _ := json.Marshal(cfg)
	n, err := c.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	return c.Check(ctx, n)
}

func TestSSHHostKey(t *testing.T) {
	port, fp := fakeSFTP(t, nil)
	r := runSSH(t, map[string]any{"host": "127.0.0.1", "port": port})
	if !r.Up || !strings.Contains(r.Message, fp) || !strings.Contains(r.Message, "SSH-2.0-") {
		t.Fatalf("sabitsiz: %+v", r)
	}
	r = runSSH(t, map[string]any{"host": "127.0.0.1", "port": port, "host_key": "SHA256:eski, " + fp, "banner": "SSH-2.0-Go"})
	if !r.Up || !strings.Contains(r.Message, "eşleşti") {
		t.Fatalf("eşleşen: %+v", r)
	}
	r = runSSH(t, map[string]any{"host": "127.0.0.1", "port": port, "host_key": "SHA256:baska"})
	if r.Up || !strings.Contains(r.Message, "değişmiş") || !strings.Contains(r.Message, fp) {
		t.Fatalf("değişen: %+v", r)
	}
	r = runSSH(t, map[string]any{"host": "127.0.0.1", "port": port, "banner": "OpenSSH_9"})
	if r.Up || !strings.Contains(r.Message, "Sürüm satırı") {
		t.Fatalf("banner: %+v", r)
	}
}

// TestSSHCokAnahtar OpenSSH gibi birden çok anahtarı olan sunucuda ilk sunulan
// ed25519 dışındaki parmak izi de sabitlenebilmeli (SAĞLAM-16).
func TestSSHCokAnahtar(t *testing.T) {
	_, ek, _ := ed25519.GenerateKey(rand.Reader)
	ec, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	rk, _ := rsa.GenerateKey(rand.Reader, 2048)
	cfg := &ssh.ServerConfig{NoClientAuth: true}
	var fps []string
	for _, k := range []any{ek, ec, rk} {
		s, err := ssh.NewSignerFromKey(k)
		if err != nil {
			t.Fatal(err)
		}
		cfg.AddHostKey(s)
		fps = append(fps, ssh.FingerprintSHA256(s.PublicKey()))
	}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	var conns atomic.Int32
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			conns.Add(1)
			go serveFakeSFTP(nc, cfg)
		}
	}()
	port := ln.Addr().(*net.TCPAddr).Port
	for _, d := range []struct {
		ad, key string
		up      bool
		conns   int32
	}{
		{"sabitsiz", "", true, 1},
		{"ed25519", fps[0], true, 1},
		{"ecdsa", fps[1], true, 2},
		{"rsa", fps[2], true, 3},
		{"eski ve rsa", "SHA256:eski, " + fps[2], true, 3},
		{"yabancı", "SHA256:baska", false, 4},
	} {
		conns.Store(0)
		r := runSSH(t, map[string]any{"host": "127.0.0.1", "port": port, "host_key": d.key})
		if r.Up != d.up || conns.Load() != d.conns {
			t.Errorf("%s: %d bağlantı, %+v", d.ad, conns.Load(), r)
		}
		if !d.up && (!strings.Contains(r.Message, "değişmiş") || !strings.Contains(r.Message, fps[0])) {
			t.Errorf("%s: %s", d.ad, r.Message)
		}
	}
}

func TestSSHNotSSH(t *testing.T) {
	// Her karşılama kendi dinleyicisini alır: ortak değişken sunucu goroutine'iyle yarışıyordu.
	serve := func(greeting string) int {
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
				c.Write([]byte(greeting))
				c.Close()
			}
		}()
		return ln.Addr().(*net.TCPAddr).Port
	}
	r := runSSH(t, map[string]any{"host": "127.0.0.1", "port": serve("220 smtp hazir\r\n")})
	if r.Up || !strings.Contains(r.Message, "SSH bağlantısı kurulamadı") {
		t.Fatalf("ssh olmayan: %+v", r)
	}
	// OpenSSH 10.3 ceza yanıtı (PerSourcePenalties).
	r = runSSH(t, map[string]any{"host": "127.0.0.1", "port": serve("Not allowed at this time\r\n")})
	if r.Up || !strings.Contains(r.Message, "PerSourcePenalties") {
		t.Fatalf("ceza: %+v", r)
	}
}

func TestSSHNormalize(t *testing.T) {
	c, _ := Get("ssh")
	bad := []map[string]any{
		{},
		{"host": "h", "port": 70000},
		{"host": "h", "host_key": "MD5:aa"},
		{"host": "h", "banner": strings.Repeat("x", 201)},
	}
	many := []string{}
	for i := 0; i < 9; i++ {
		many = append(many, "SHA256:k"+strconv.Itoa(i))
	}
	bad = append(bad, map[string]any{"host": "h", "host_key": strings.Join(many, " ")})
	for _, b := range bad {
		raw, _ := json.Marshal(b)
		if _, err := c.Normalize(raw); err == nil {
			t.Fatalf("hata bekleniyordu: %v", b)
		}
	}
	raw, _ := json.Marshal(map[string]any{"host": " h ", "host_key": "SHA256:a\nSHA256:b,"})
	n, err := c.Normalize(raw)
	if err != nil || !strings.Contains(string(n), `"host_key":"SHA256:a, SHA256:b"`) || !strings.Contains(string(n), `"port":22`) {
		t.Fatalf("normalize: %s %v", n, err)
	}
}
