package check

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"encoding/binary"
	"net"
	"strings"
	"testing"
	"time"
)

// radFake sahte RADIUS sunucusu: istekteki Message-Authenticator'ı ve
// parolayı doğrular, code ile yanıt verir. drop>0 ise ilk drop isteği yutar.
func radFake(t *testing.T, secret string, code byte, wantPass string, drop int, signMA bool) int {
	t.Helper()
	pc, err := net.ListenPacket("udp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pc.Close() })
	go func() {
		buf := make([]byte, 4096)
		for {
			n, from, err := pc.ReadFrom(buf)
			if err != nil {
				return
			}
			if drop > 0 {
				drop--
				continue
			}
			req := append([]byte(nil), buf[:n]...)
			auth := req[4:20]
			// Message-Authenticator ve parola denetimi
			var ma, hidden []byte
			maOff := -1
			for i := 20; i < len(req); i += int(req[i+1]) {
				switch req[i] {
				case radAttrMsgAuth:
					ma = append([]byte(nil), req[i+2:i+18]...)
					maOff = i + 2
				case radAttrUserPass:
					hidden = req[i+2 : i+int(req[i+1])]
				}
			}
			cp := append([]byte(nil), req...)
			if maOff < 0 {
				continue
			}
			copy(cp[maOff:maOff+16], make([]byte, 16))
			m := hmac.New(md5.New, []byte(secret))
			m.Write(cp)
			if !hmac.Equal(m.Sum(nil), ma) {
				continue // yanlış sırla gelen istek: sessizce at
			}
			c := code
			if wantPass != "" && !bytes.Equal(hidden, radHidePassword(wantPass, secret, auth)) {
				c = radAccessReject
			}
			var attrs bytes.Buffer
			radAttr(&attrs, radAttrReplyMsg, []byte("hello"))
			maPos := -1
			if signMA {
				maPos = attrs.Len() + 2
				radAttr(&attrs, radAttrMsgAuth, make([]byte, 16))
			}
			resp := make([]byte, 20+attrs.Len())
			resp[0], resp[1] = c, req[1]
			binary.BigEndian.PutUint16(resp[2:], uint16(len(resp)))
			copy(resp[4:20], auth)
			copy(resp[20:], attrs.Bytes())
			if maPos >= 0 {
				mm := hmac.New(md5.New, []byte(secret))
				mm.Write(resp)
				copy(resp[20+maPos:], mm.Sum(nil))
			}
			h := md5.New()
			h.Write(resp)
			h.Write([]byte(secret))
			copy(resp[4:20], h.Sum(nil))
			pc.WriteTo(resp, from)
		}
	}()
	return pc.LocalAddr().(*net.UDPAddr).Port
}

func TestRADIUS(t *testing.T) {
	cases := []struct {
		name    string
		code    byte
		pass    string
		cfg     map[string]any
		up      bool
		msgPart string
		drop    int
		signMA  bool
	}{
		{name: "reject any", code: radAccessAccept, pass: "dogru", cfg: map[string]any{"password": "yanlis"}, up: true, msgPart: "Access-Reject: hello"},
		{name: "reject accept", code: radAccessAccept, pass: "dogru", cfg: map[string]any{"password": "yanlis", "expect": "accept"}, up: false, msgPart: "Access-Reject"},
		{name: "accept", code: radAccessAccept, pass: "uzun-parola-17-karakterden-fazla", cfg: map[string]any{"username": "u", "password": "uzun-parola-17-karakterden-fazla", "expect": "accept"}, up: true, msgPart: "Access-Accept", signMA: true},
		{name: "challenge", code: radAccessChallenge, cfg: map[string]any{}, up: true, msgPart: "Access-Challenge"},
		{name: "unknown code", code: 4, cfg: map[string]any{}, up: false, msgPart: "kodu 4"},
		{name: "resend after loss", code: radAccessAccept, cfg: map[string]any{}, up: true, msgPart: "Access-Accept", drop: 1},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			port := radFake(t, "sir", tc.code, tc.pass, tc.drop, tc.signMA)
			cfg := map[string]any{"host": "127.0.0.1", "port": port, "secret": "sir"}
			for k, v := range tc.cfg {
				cfg[k] = v
			}
			r := runKind(t, "radius", cfg, 5*time.Second)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msgPart) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}
	t.Run("wrong secret timeout", func(t *testing.T) {
		port := radFake(t, "sir", radAccessAccept, "", 0, false)
		r := runKind(t, "radius", map[string]any{"host": "127.0.0.1", "port": port, "secret": "baska"}, 1500*time.Millisecond)
		if r.Up || !strings.Contains(r.Message, "zaman aşımı") {
			t.Fatalf("up=%v msg=%q", r.Up, r.Message)
		}
	})
}

func TestRADIUSParseSecretMismatch(t *testing.T) {
	auth := make([]byte, 16)
	resp := make([]byte, 20)
	resp[0], resp[1] = radAccessAccept, 7
	binary.BigEndian.PutUint16(resp[2:], 20)
	h := md5.New()
	h.Write(resp[:4])
	h.Write(auth)
	h.Write([]byte("a"))
	copy(resp[4:20], h.Sum(nil))
	if _, ok, err := radParse(resp, 7, auth, "a"); !ok || err != nil {
		t.Fatalf("ok=%v err=%v", ok, err)
	}
	if _, _, err := radParse(resp, 7, auth, "b"); err != errRadSecret {
		t.Fatalf("err=%v", err)
	}
	if _, ok, _ := radParse(resp, 8, auth, "a"); ok {
		t.Fatal("id mismatch accepted")
	}
}

func TestRADIUSNormalize(t *testing.T) {
	c, _ := Get("radius")
	for _, bad := range []string{`{"secret":"s"}`, `{"host":"h"}`, `{"host":"h","secret":"s","expect":"x"}`, `{"host":"h","secret":"s","port":70000}`} {
		if _, err := c.Normalize([]byte(bad)); err == nil {
			t.Fatalf("accepted %s", bad)
		}
	}
	n, err := c.Normalize([]byte(`{"host":" h ","secret":"s"}`))
	if err != nil || !strings.Contains(string(n), `"port":1812`) || !strings.Contains(string(n), `"expect":"any"`) {
		t.Fatalf("%s %v", n, err)
	}
}
