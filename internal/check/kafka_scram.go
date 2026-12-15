package check

import (
	"crypto/hmac"
	"crypto/pbkdf2"
	"crypto/rand"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"fmt"
	"hash"
	"strconv"
	"strings"
)

// scramLogin RFC 5802 SCRAM istemcisi (kanal bağlama yok: gs2 "n,,").
// step bir istemci iletisini gönderip sunucu iletisini döndürür. nonce boşsa
// rastgele üretilir (test sabit verir). Sunucu imzası doğrulanmazsa hata:
// ileti yalnız "kimlik doğrulama" olarak kalır, ayrıntı sızdırılmaz.
func scramLogin(step func([]byte) ([]byte, error), mech, user, pass, nonce string) error {
	var h func() hash.Hash
	switch mech {
	case "scram-sha-256":
		h = sha256.New
	case "scram-sha-512":
		h = sha512.New
	default:
		return kafkaErr{fmt.Sprintf("Desteklenmeyen SASL yöntemi: %s", mech)}
	}
	if nonce == "" {
		b := make([]byte, 18)
		rand.Read(b)
		nonce = base64.RawStdEncoding.EncodeToString(b)
	}
	esc := strings.NewReplacer("=", "=3D", ",", "=2C")
	first := "n=" + esc.Replace(user) + ",r=" + nonce
	srv, err := step([]byte("n,," + first))
	if err != nil {
		return err
	}
	sfm := string(srv)
	var rn, salt64, iters string
	for _, f := range strings.Split(sfm, ",") {
		k, v, _ := strings.Cut(f, "=")
		switch k {
		case "r":
			rn = v
		case "s":
			salt64 = v
		case "i":
			iters = v
		case "e":
			return errKafkaAuth
		}
	}
	salt, err1 := base64.StdEncoding.DecodeString(salt64)
	it, err2 := strconv.Atoi(iters)
	if err1 != nil || err2 != nil || len(rn) <= len(nonce) || !strings.HasPrefix(rn, nonce) || it < 1 || it > 1_000_000 {
		return kafkaErr{"Broker geçersiz SCRAM yanıtı verdi"}
	}
	salted, err := pbkdf2.Key(h, pass, salt, it, h().Size())
	if err != nil {
		return kafkaErr{"SCRAM anahtarı türetilemedi"}
	}
	mac := func(key []byte, s string) []byte {
		m := hmac.New(h, key)
		m.Write([]byte(s))
		return m.Sum(nil)
	}
	clientKey := mac(salted, "Client Key")
	sh := h()
	sh.Write(clientKey)
	stored := sh.Sum(nil)
	final := "c=biws,r=" + rn
	auth := first + "," + sfm + "," + final
	sig := mac(stored, auth)
	for i := range sig {
		sig[i] ^= clientKey[i]
	}
	srv, err = step([]byte(final + ",p=" + base64.StdEncoding.EncodeToString(sig)))
	if err != nil {
		return err
	}
	v, ok := strings.CutPrefix(string(srv), "v=")
	if !ok {
		return errKafkaAuth
	}
	got, err := base64.StdEncoding.DecodeString(v)
	if err != nil || !hmac.Equal(got, mac(mac(salted, "Server Key"), auth)) {
		return kafkaErr{"Broker SCRAM imzası doğrulanamadı"}
	}
	return nil
}
