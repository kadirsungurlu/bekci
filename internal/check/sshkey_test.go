package check

import (
	"context"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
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

func TestSSHNotSSH(t *testing.T) {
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
			c.Write([]byte("220 smtp hazir\r\n"))
			c.Close()
		}
	}()
	r := runSSH(t, map[string]any{"host": "127.0.0.1", "port": ln.Addr().(*net.TCPAddr).Port})
	if r.Up || !strings.Contains(r.Message, "SSH bağlantısı kurulamadı") {
		t.Fatalf("ssh olmayan: %+v", r)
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
