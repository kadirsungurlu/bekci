package check

// HTTP NTLM kimlik doğrulama (ÜRÜN-47): IIS/Exchange/SharePoint gibi Windows
// tümleşik kimlik isteyen adresler için NTLMv2 istemcisi. Kütüphanesiz:
// MD4 golang.org/x/crypto/md4'ten, gerisi HMAC-MD5. Yalnız kimlik doğrulama
// yapılır (oturum imzalama/şifreleme yok); el sıkışma aynı TCP bağlantısında
// yürümek zorunda olduğundan NTLM açıkken istemci HTTP/1.1 ve tek bağlantı
// kullanır (newHTTPClient).

import (
	"bytes"
	"crypto/hmac"
	"crypto/md5"
	"crypto/rand"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf16"

	"golang.org/x/crypto/md4"
)

const (
	ntlmUnicode       = 0x00000001
	ntlmRequestTarget = 0x00000004
	ntlmNTLM          = 0x00000200
	ntlmAlwaysSign    = 0x00008000
	ntlmExtendedSS    = 0x00080000
	ntlmTargetInfo    = 0x00800000
	ntlm128           = 0x20000000
	ntlm56            = 0x80000000

	ntlmFlags = ntlmUnicode | ntlmRequestTarget | ntlmNTLM | ntlmAlwaysSign | ntlmExtendedSS | ntlmTargetInfo | ntlm128 | ntlm56
)

var ntlmSig = []byte("NTLMSSP\x00")

var errNTLMBad = errors.New("NTLM sunucu yanıtı geçersiz")

// ntlmSplitUser "ALAN\kullanıcı" biçimini ayırır; "kullanıcı@alan" (UPN)
// alan boş bırakılarak olduğu gibi gönderilir.
func ntlmSplitUser(s string) (domain, user string) {
	if i := strings.IndexByte(s, '\\'); i >= 0 {
		return s[:i], s[i+1:]
	}
	return "", s
}

func utf16le(s string) []byte {
	u := utf16.Encode([]rune(s))
	b := make([]byte, 2*len(u))
	for i, r := range u {
		binary.LittleEndian.PutUint16(b[2*i:], r)
	}
	return b
}

func hmacMD5(key []byte, parts ...[]byte) []byte {
	h := hmac.New(md5.New, key)
	for _, p := range parts {
		h.Write(p)
	}
	return h.Sum(nil)
}

// ntlmV2Key NTOWFv2: HMAC_MD5(MD4(UTF16(parola)), UTF16(BÜYÜK(kullanıcı) + alan)).
func ntlmV2Key(user, pass, domain string) []byte {
	h := md4.New()
	h.Write(utf16le(pass))
	return hmacMD5(h.Sum(nil), utf16le(strings.ToUpper(user)+domain))
}

// ntlmNegotiate 1. ileti (alan/iş istasyonu boş).
func ntlmNegotiate() []byte {
	b := make([]byte, 32)
	copy(b, ntlmSig)
	binary.LittleEndian.PutUint32(b[8:], 1)
	binary.LittleEndian.PutUint32(b[12:], ntlmFlags)
	return b
}

type ntlmChallenge struct {
	flags      uint32
	challenge  []byte
	targetInfo []byte
}

func ntlmSecBuf(msg []byte, off int) ([]byte, error) {
	if len(msg) < off+8 {
		return nil, errNTLMBad
	}
	l := int(binary.LittleEndian.Uint16(msg[off:]))
	o := int(binary.LittleEndian.Uint32(msg[off+4:]))
	if l == 0 {
		return nil, nil
	}
	if o < 0 || o+l > len(msg) {
		return nil, errNTLMBad
	}
	return msg[o : o+l], nil
}

func parseNTLMChallenge(msg []byte) (*ntlmChallenge, error) {
	if len(msg) < 32 || !bytes.Equal(msg[:8], ntlmSig) || binary.LittleEndian.Uint32(msg[8:]) != 2 {
		return nil, errNTLMBad
	}
	c := &ntlmChallenge{flags: binary.LittleEndian.Uint32(msg[20:]), challenge: msg[24:32]}
	if len(msg) >= 48 {
		ti, err := ntlmSecBuf(msg, 40)
		if err != nil {
			return nil, errNTLMBad
		}
		c.targetInfo = ti
	}
	return c, nil
}

// ntlmAvTimestamp hedef bilgisindeki MsvAvTimestamp (7) değeri; yoksa nil.
func ntlmAvTimestamp(ti []byte) []byte {
	for len(ti) >= 4 {
		id := binary.LittleEndian.Uint16(ti)
		l := int(binary.LittleEndian.Uint16(ti[2:]))
		if id == 0 || len(ti) < 4+l {
			return nil
		}
		if id == 7 && l == 8 {
			return ti[4:12]
		}
		ti = ti[4+l:]
	}
	return nil
}

func ntlmFileTime(t time.Time) []byte {
	b := make([]byte, 8)
	binary.LittleEndian.PutUint64(b, uint64(t.UnixNano()/100+116444736000000000))
	return b
}

// ntlmV2Responses NTLMv2 ve LMv2 yanıtlarını üretir (MS-NLMP 3.3.2).
func ntlmV2Responses(key, serverCh, clientCh, ts, targetInfo []byte) (nt, lm []byte) {
	temp := []byte{1, 1, 0, 0, 0, 0, 0, 0}
	temp = append(temp, ts...)
	temp = append(temp, clientCh...)
	temp = append(temp, 0, 0, 0, 0)
	temp = append(temp, targetInfo...)
	temp = append(temp, 0, 0, 0, 0)
	proof := hmacMD5(key, serverCh, temp)
	nt = append(proof, temp...)
	lm = append(hmacMD5(key, serverCh, clientCh), clientCh...)
	return nt, lm
}

// ntlmAuthenticate 3. ileti.
func ntlmAuthenticate(ch *ntlmChallenge, user, pass, domain string, clientCh []byte, now time.Time) []byte {
	ts := ntlmAvTimestamp(ch.targetInfo)
	if ts == nil {
		ts = ntlmFileTime(now)
	}
	nt, lm := ntlmV2Responses(ntlmV2Key(user, pass, domain), ch.challenge, clientCh, ts, ch.targetInfo)
	flags := ch.flags & ntlmFlags
	if flags&ntlmUnicode == 0 {
		flags |= ntlmUnicode // OEM kodlama desteklenmez; sunucular Unicode'u kabul eder
	}
	fields := [][]byte{lm, nt, utf16le(domain), utf16le(user), nil, nil}
	b := make([]byte, 64)
	copy(b, ntlmSig)
	binary.LittleEndian.PutUint32(b[8:], 3)
	off := 64
	for i, f := range fields {
		p := 12 + 8*i
		binary.LittleEndian.PutUint16(b[p:], uint16(len(f)))
		binary.LittleEndian.PutUint16(b[p+2:], uint16(len(f)))
		binary.LittleEndian.PutUint32(b[p+4:], uint32(off))
		off += len(f)
	}
	binary.LittleEndian.PutUint32(b[60:], flags)
	for _, f := range fields {
		b = append(b, f...)
	}
	return b
}

// ntlmTransport isteği NTLM el sıkışmasıyla gönderir. Sunucu NTLM istemezse
// ilk yanıt olduğu gibi döner.
type ntlmTransport struct {
	base            http.RoundTripper
	user, pass, dom string
}

func ntlmHeader(h http.Header) (string, bool) {
	for _, v := range h.Values("Www-Authenticate") {
		if v == "NTLM" || strings.HasPrefix(v, "NTLM ") {
			return strings.TrimSpace(strings.TrimPrefix(v, "NTLM")), true
		}
	}
	return "", false
}

func (t *ntlmTransport) clone(req *http.Request, auth string) (*http.Request, error) {
	r := req.Clone(req.Context())
	if req.Body != nil && req.GetBody != nil {
		body, err := req.GetBody()
		if err != nil {
			return nil, err
		}
		r.Body = body
	}
	r.Header.Set("Authorization", auth)
	return r, nil
}

func drain(resp *http.Response) {
	io.Copy(io.Discard, io.LimitReader(resp.Body, 64<<10))
	resp.Body.Close()
}

func (t *ntlmTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	r1, err := t.clone(req, "NTLM "+base64.StdEncoding.EncodeToString(ntlmNegotiate()))
	if err != nil {
		return nil, err
	}
	resp, err := t.base.RoundTrip(r1)
	if err != nil || resp.StatusCode != http.StatusUnauthorized {
		return resp, err
	}
	tok, ok := ntlmHeader(resp.Header)
	if !ok || tok == "" {
		return resp, nil // NTLM sunulmuyor: 401 olduğu gibi değerlendirilir
	}
	msg, err := base64.StdEncoding.DecodeString(tok)
	if err != nil {
		drain(resp)
		return nil, errNTLMBad
	}
	ch, err := parseNTLMChallenge(msg)
	if err != nil {
		drain(resp)
		return nil, err
	}
	drain(resp) // bağlantı açık kalsın: 3. ileti aynı bağlantıdan gitmeli
	clientCh := make([]byte, 8)
	rand.Read(clientCh)
	auth := ntlmAuthenticate(ch, t.user, t.pass, t.dom, clientCh, time.Now())
	r3, err := t.clone(req, "NTLM "+base64.StdEncoding.EncodeToString(auth))
	if err != nil {
		return nil, err
	}
	return t.base.RoundTrip(r3)
}
