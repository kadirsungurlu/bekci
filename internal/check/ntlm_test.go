package check

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
)

// MS-NLMP 4.2.4 NTLMv2 sabit vektörleri.
func TestNTLMv2Vector(t *testing.T) {
	key := ntlmV2Key("User", "Password", "Domain")
	if got := hex.EncodeToString(key); got != "0c868a403bfd7a93a3001ef22ef02e3f" {
		t.Fatalf("ResponseKeyNT %s", got)
	}
	serverCh, _ := hex.DecodeString("0123456789abcdef")
	clientCh := bytes.Repeat([]byte{0xaa}, 8)
	ti, _ := hex.DecodeString("02000c0044006f006d00610069006e0001000c0053006500720076006500720000000000")
	nt, lm := ntlmV2Responses(key, serverCh, clientCh, make([]byte, 8), ti)
	if got := hex.EncodeToString(nt[:16]); got != "68cd0ab851e51c96aabc927bebef6a1c" {
		t.Errorf("NTProofStr %s", got)
	}
	if got := hex.EncodeToString(lm); got != "86c35097ac9cec102554764a57cccc19aaaaaaaaaaaaaaaa" {
		t.Errorf("LMv2 %s", got)
	}
}

// ntlmTestServer IIS benzeri: kimliksiz 401 NTLM, 1. iletiye meydan okuma,
// 3. iletiyi aynı bağlantıda ve parolayı doğrulayarak kabul eder.
func ntlmTestServer(t *testing.T, user, pass, domain string) *httptest.Server {
	serverCh := []byte{1, 2, 3, 4, 5, 6, 7, 8}
	ti, _ := hex.DecodeString("02000c0044006f006d00610069006e0000000000")
	var mu sync.Mutex
	challenged := map[string]bool{}
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		auth := r.Header.Get("Authorization")
		if !strings.HasPrefix(auth, "NTLM ") {
			w.Header().Set("WWW-Authenticate", "NTLM")
			w.WriteHeader(401)
			return
		}
		msg, _ := base64.StdEncoding.DecodeString(auth[5:])
		switch binary.LittleEndian.Uint32(msg[8:]) {
		case 1:
			ch := make([]byte, 48)
			copy(ch, ntlmSig)
			binary.LittleEndian.PutUint32(ch[8:], 2)
			binary.LittleEndian.PutUint32(ch[20:], ntlmFlags)
			copy(ch[24:], serverCh)
			binary.LittleEndian.PutUint16(ch[40:], uint16(len(ti)))
			binary.LittleEndian.PutUint16(ch[42:], uint16(len(ti)))
			binary.LittleEndian.PutUint32(ch[44:], 48)
			ch = append(ch, ti...)
			mu.Lock()
			challenged[r.RemoteAddr] = true
			mu.Unlock()
			w.Header().Set("WWW-Authenticate", "NTLM "+base64.StdEncoding.EncodeToString(ch))
			w.WriteHeader(401)
		case 3:
			mu.Lock()
			same := challenged[r.RemoteAddr]
			mu.Unlock()
			nt, _ := ntlmSecBuf(msg, 20)
			dom, _ := ntlmSecBuf(msg, 28)
			usr, _ := ntlmSecBuf(msg, 36)
			ok := same && len(nt) > 16 && bytes.Equal(dom, utf16le(domain)) && bytes.Equal(usr, utf16le(user))
			if ok {
				want := hmacMD5(ntlmV2Key(user, pass, domain), serverCh, nt[16:])
				ok = bytes.Equal(want, nt[:16])
			}
			if !ok {
				w.WriteHeader(401)
				return
			}
			w.Write([]byte("hos geldin"))
		}
	}))
}

func TestHTTPNTLM(t *testing.T) {
	srv := ntlmTestServer(t, "izleme", "Gizli.123", "Domain")
	defer srv.Close()
	res := run(t, "http", map[string]any{"url": srv.URL, "auth_method": "ntlm", "basic_user": `Domain\izleme`, "basic_pass": "Gizli.123", "keyword": "hos geldin"})
	if !res.Up {
		t.Fatalf("doğru parola: %q", res.Message)
	}
	res = run(t, "http", map[string]any{"url": srv.URL, "auth_method": "ntlm", "basic_user": `Domain\izleme`, "basic_pass": "yanlis"})
	if res.Up || !strings.Contains(res.Message, "401") {
		t.Fatalf("yanlış parola: up=%v %q", res.Up, res.Message)
	}
	// Temel kimlikle aynı sunucu 401 verir.
	if res := run(t, "http", map[string]any{"url": srv.URL, "basic_user": `Domain\izleme`, "basic_pass": "Gizli.123"}); res.Up {
		t.Fatal("basic ile up olmamalı")
	}
}

func TestHTTPNTLMNormalize(t *testing.T) {
	if _, err := (httpChecker{}).Normalize([]byte(`{"url":"https://x.test","auth_method":"ntlm"}`)); err == nil {
		t.Error("kimliksiz ntlm kabul edildi")
	}
	if _, err := (httpChecker{}).Normalize([]byte(`{"url":"https://x.test","auth_method":"kerberos"}`)); err == nil {
		t.Error("bilinmeyen yöntem kabul edildi")
	}
	raw, err := (httpChecker{}).Normalize([]byte(`{"url":"https://x.test","auth_method":"basic"}`))
	if err != nil || strings.Contains(string(raw), "auth_method") {
		t.Errorf("basic boş kaydedilmeli: %s %v", raw, err)
	}
}

func TestNTLMBadChallenge(t *testing.T) {
	if _, err := parseNTLMChallenge([]byte("NTLMSSP\x00\x02\x00\x00\x00")); err == nil {
		t.Error("kısa ileti kabul edildi")
	}
}
