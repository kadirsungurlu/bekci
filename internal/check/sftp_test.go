package check

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"encoding/binary"
	"encoding/json"
	"encoding/pem"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/ssh"
)

// fakeSFTP bellek içi SSH sunucusu: parola "gizli" ya da verilen anahtar,
// sftp alt sistemi INIT + STAT ("/var/yedek" klasör, "/var/a.tgz" 5 bayt).
func fakeSFTP(t *testing.T, clientKey ssh.PublicKey) (port int, hostFP string) {
	t.Helper()
	_, hk, _ := ed25519.GenerateKey(rand.Reader)
	signer, _ := ssh.NewSignerFromKey(hk)
	cfg := &ssh.ServerConfig{
		PasswordCallback: func(c ssh.ConnMetadata, p []byte) (*ssh.Permissions, error) {
			if c.User() == "ali" && string(p) == "gizli" {
				return nil, nil
			}
			return nil, io.EOF
		},
		PublicKeyCallback: func(c ssh.ConnMetadata, k ssh.PublicKey) (*ssh.Permissions, error) {
			if clientKey != nil && string(k.Marshal()) == string(clientKey.Marshal()) {
				return nil, nil
			}
			return nil, io.EOF
		},
	}
	cfg.AddHostKey(signer)
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			nc, err := ln.Accept()
			if err != nil {
				return
			}
			go serveFakeSFTP(nc, cfg)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port, ssh.FingerprintSHA256(signer.PublicKey())
}

func serveFakeSFTP(nc net.Conn, cfg *ssh.ServerConfig) {
	defer nc.Close()
	_, chans, reqs, err := ssh.NewServerConn(nc, cfg)
	if err != nil {
		return
	}
	go ssh.DiscardRequests(reqs)
	for nch := range chans {
		ch, creqs, err := nch.Accept()
		if err != nil {
			return
		}
		go func() {
			for r := range creqs {
				ok := r.Type == "subsystem" && len(r.Payload) > 4 && string(r.Payload[4:]) == "sftp"
				r.Reply(ok, nil)
				if ok {
					go fakeSFTPLoop(ch)
				}
			}
		}()
	}
}

func fakeSFTPLoop(ch ssh.Channel) {
	defer ch.Close()
	for {
		typ, b, err := sftpRead(ch)
		if err != nil {
			return
		}
		switch typ {
		case sftpFxpInit:
			sftpWrite(ch, sftpFxpVersion, binary.BigEndian.AppendUint32(nil, 3))
		case sftpFxpStat:
			id := b[:4]
			path, _, _ := sftpString(b[4:])
			out := append([]byte{}, id...)
			switch path {
			case "/var/yedek":
				out = binary.BigEndian.AppendUint32(out, 0x4)
				out = binary.BigEndian.AppendUint32(out, 0040755)
				sftpWrite(ch, sftpFxpAttrs, out)
			case "/var/a.tgz":
				out = binary.BigEndian.AppendUint32(out, 0x1|0x4)
				out = binary.BigEndian.AppendUint64(out, 5)
				out = binary.BigEndian.AppendUint32(out, 0100644)
				sftpWrite(ch, sftpFxpAttrs, out)
			default:
				out = binary.BigEndian.AppendUint32(out, 2)
				out = binary.BigEndian.AppendUint32(out, 0)
				out = binary.BigEndian.AppendUint32(out, 0)
				sftpWrite(ch, sftpFxpStatus, out)
			}
		}
	}
}

func TestSFTP(t *testing.T) {
	_, ck, _ := ed25519.GenerateKey(rand.Reader)
	blk, err := ssh.MarshalPrivateKey(ck, "")
	if err != nil {
		t.Fatal(err)
	}
	keyPEM := string(pem.EncodeToMemory(blk))
	cpub, _ := ssh.NewPublicKey(ck.Public())
	port, fp := fakeSFTP(t, cpub)
	base := func(extra map[string]any) map[string]any {
		m := map[string]any{"host": "127.0.0.1", "port": port, "username": "ali", "password": "gizli"}
		for k, v := range extra {
			m[k] = v
		}
		return m
	}
	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"parola", base(nil), true, "sunucu anahtarı " + fp},
		{"yanlış parola", base(map[string]any{"password": "x"}), false, "Giriş reddedildi"},
		{"anahtar", base(map[string]any{"password": "", "private_key": keyPEM, "host_key": fp}), true, "SFTP girişi tamam"},
		{"anahtar sabit yanlış", base(map[string]any{"host_key": "SHA256:baska"}), false, "Sunucu anahtarı değişmiş"},
		{"klasör", base(map[string]any{"path": "/var/yedek"}), true, "klasör var: /var/yedek"},
		{"dosya", base(map[string]any{"path": "/var/a.tgz"}), true, "dosya var: /var/a.tgz (5 bayt)"},
		{"yol yok", base(map[string]any{"path": "/yok"}), false, "Yol bulunamadı: /yok"},
		{"bozuk anahtar", base(map[string]any{"private_key": "bozuk"}), false, "Özel anahtar okunamadı"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			raw, _ := json.Marshal(tc.cfg)
			n, err := sftpChecker{}.Normalize(raw)
			if err != nil {
				t.Fatalf("Normalize: %v", err)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			r := sftpChecker{}.Check(ctx, n)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
	for _, bad := range []string{`{"host":"x","username":"a"}`, `{"host":"x","password":"p"}`, `{"host":"x","username":"a","password":"p","host_key":"MD5:aa"}`} {
		if _, err := (sftpChecker{}).Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("kabul edilmemeliydi: %s", bad)
		}
	}
}
