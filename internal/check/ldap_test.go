package check

import (
	"bufio"
	"context"
	"crypto/tls"
	"encoding/json"
	"net"
	"strconv"
	"strings"
	"testing"
	"time"
)

// ldapFake sahte LDAP sunucusu: bind (anonim ya da dn/pass), StartTLS, base
// arama (yalnız base == "dc=ornek,dc=com" kayıt döndürür).
type ldapFake struct {
	dn, pass  string
	noAnon    bool
	tlsOnly   bool // baştan TLS
	cert      tls.Certificate
	searchHit string
}

func (f *ldapFake) start(t *testing.T) int {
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
			go f.serve(c)
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func ldapReply(id int, op []byte) []byte { return ber(0x30, berInt(0x02, id), op) }

func ldapRes(tag byte, code int, diag string) []byte {
	return ber(tag, berInt(0x0a, code), berStr(0x04, ""), berStr(0x04, diag))
}

func (f *ldapFake) serve(c net.Conn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(5 * time.Second))
	if f.tlsOnly {
		c = tls.Server(c, &tls.Config{Certificates: []tls.Certificate{f.cert}})
	}
	r := bufio.NewReader(c)
	for {
		body, err := ldapReadMsg(r)
		if err != nil {
			return
		}
		id, op, _, err := ldapParseMsg(body)
		if err != nil {
			return
		}
		switch op.tag {
		case 0x60: // bind
			_, rest, _ := berParse(op.val)
			dnT, rest, _ := berParse(rest)
			pwT, _, _ := berParse(rest)
			dn, pw := string(dnT.val), string(pwT.val)
			code := 0
			if (dn == "" && f.noAnon) || (dn != "" && (dn != f.dn || pw != f.pass)) {
				code = 49
			}
			c.Write(ldapReply(id, ldapRes(0x61, code, "80090308: LdapErr")))
		case 0x77: // StartTLS
			c.Write(ldapReply(id, ldapRes(0x78, 0, "")))
			tc := tls.Server(c, &tls.Config{Certificates: []tls.Certificate{f.cert}})
			if err := tc.Handshake(); err != nil {
				return
			}
			c, r = tc, bufio.NewReader(tc)
		case 0x63: // search
			baseT, _, _ := berParse(op.val)
			if string(baseT.val) == f.searchHit {
				c.Write(ldapReply(id, ber(0x64, berStr(0x04, f.searchHit), ber(0x30))))
				c.Write(ldapReply(id, ldapRes(0x65, 0, "")))
			} else {
				c.Write(ldapReply(id, ldapRes(0x65, 32, "")))
			}
		case 0x42:
			return
		}
	}
}

func ldapRun(t *testing.T, cfg map[string]any) Result {
	t.Helper()
	raw, _ := json.Marshal(cfg)
	n, err := ldapChecker{}.Normalize(raw)
	if err != nil {
		t.Fatalf("normalize: %v", err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 4*time.Second)
	defer cancel()
	return ldapChecker{}.Check(ctx, n)
}

func TestLDAPCheck(t *testing.T) {
	cert := generateTestCert(t)
	f := &ldapFake{dn: "cn=bekci,dc=ornek,dc=com", pass: "gizli", cert: cert, searchHit: "dc=ornek,dc=com"}
	port := f.start(t)
	base := map[string]any{"host": "127.0.0.1", "port": port}
	with := func(kv ...any) map[string]any {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for i := 0; i < len(kv); i += 2 {
			m[kv[i].(string)] = kv[i+1]
		}
		return m
	}

	cases := []struct {
		name string
		cfg  map[string]any
		up   bool
		msg  string
	}{
		{"anonim", with(), true, "anonim"},
		{"dn", with("bind_dn", f.dn, "password", "gizli"), true, "bind tamam"},
		{"yanlış parola", with("bind_dn", f.dn, "password", "x"), false, "invalidCredentials (49)"},
		{"arama", with("bind_dn", f.dn, "password", "gizli", "base_dn", "dc=ornek,dc=com"), true, "arama tamam"},
		{"arama yok", with("base_dn", "dc=yok"), false, "noSuchObject"},
		{"starttls", with("security", "starttls", "ignore_tls", true, "bind_dn", f.dn, "password", "gizli", "base_dn", "dc=ornek,dc=com"), true, "arama tamam"},
		{"starttls doğrulama", with("security", "starttls"), false, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			r := ldapRun(t, tc.cfg)
			if r.Up != tc.up || !strings.Contains(r.Message, tc.msg) {
				t.Fatalf("up=%v msg=%q", r.Up, r.Message)
			}
		})
	}

	fa := &ldapFake{noAnon: true, cert: cert}
	r := ldapRun(t, map[string]any{"host": "127.0.0.1", "port": fa.start(t)})
	if r.Up || !strings.Contains(r.Message, "Bind reddedildi") {
		t.Fatalf("anonim kapalı: %+v", r)
	}

	ft := &ldapFake{tlsOnly: true, cert: cert}
	r = ldapRun(t, map[string]any{"host": "127.0.0.1", "port": ft.start(t), "security": "tls", "ignore_tls": true})
	if !r.Up || r.Cert == nil {
		t.Fatalf("ldaps: %+v", r)
	}
}

func TestLDAPNormalize(t *testing.T) {
	bad := []string{`{}`, `{"host":"a","security":"x"}`, `{"host":"a","password":"p"}`, `{"host":"a","bind_dn":"cn=a"}`, `{"host":"a","port":70000}`}
	for _, s := range bad {
		if _, err := (ldapChecker{}).Normalize(json.RawMessage(s)); err == nil {
			t.Errorf("geçmeli değildi: %s", s)
		}
	}
	out, err := ldapChecker{}.Normalize(json.RawMessage(`{"host":" dc1 ","security":"tls"}`))
	if err != nil {
		t.Fatal(err)
	}
	var c LDAPConfig
	json.Unmarshal(out, &c)
	if c.Port != 636 || c.Host != "dc1" {
		t.Fatalf("%+v", c)
	}
	if got := (ldapChecker{}).Target(out); got != "ldaps://dc1:"+strconv.Itoa(636) {
		t.Fatal(got)
	}
}

func TestBERRoundTrip(t *testing.T) {
	for _, n := range []int{0, 1, 127, 128, 255, 256, 70000} {
		b := berInt(0x02, n)
		v, rest, err := berParse(b)
		if err != nil || len(rest) != 0 || berToInt(v.val) != n {
			t.Fatalf("%d: %v %v", n, err, v)
		}
	}
	long := strings.Repeat("a", 300)
	v, _, err := berParse(berStr(0x04, long))
	if err != nil || string(v.val) != long {
		t.Fatal("uzun dize")
	}
	for _, b := range [][]byte{{0x04}, {0x04, 0x85, 1, 1, 1, 1, 1}, {0x04, 0x05, 1}, {0x1f, 0x00}} {
		if _, _, err := berParse(b); err == nil {
			t.Errorf("bozuk kabul edildi: %x", b)
		}
	}
}
