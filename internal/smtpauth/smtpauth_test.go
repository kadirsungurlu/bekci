package smtpauth

import (
	"encoding/base64"
	"net/smtp"
	"testing"
)

// Exchange ve Microsoft 365 yalnız AUTH LOGIN sunar.
func TestGiris(t *testing.T) {
	yeni := func() smtp.Auth { return New("ali", "g:i\"z", "h") }
	a := yeni()
	m, ilk, err := a.Start(&smtp.ServerInfo{Name: "h", TLS: true, Auth: []string{"login", "XOAUTH2"}})
	if err != nil || m != "LOGIN" || ilk != nil {
		t.Fatalf("LOGIN: %q %q %v", m, ilk, err)
	}
	for _, want := range []string{"ali", "g:i\"z"} {
		if b, err := a.Next([]byte("?"), true); err != nil || string(b) != want {
			t.Fatalf("adım: %q %v, beklenen %q", b, err, want)
		}
	}
	if _, err := a.Next(nil, false); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Next([]byte("?"), true); err == nil {
		t.Error("üçüncü soru kabul edildi")
	}
	if _, _, err := yeni().Start(&smtp.ServerInfo{Name: "h", Auth: []string{"LOGIN"}}); err == nil {
		t.Error("parola şifresiz bağlantıda gönderilecekti")
	}
	m, ilk, err = yeni().Start(&smtp.ServerInfo{Name: "h", TLS: true, Auth: []string{"LOGIN", "PLAIN"}})
	if err != nil || m != "PLAIN" || base64.StdEncoding.EncodeToString(ilk) != "AGFsaQBnOmkieg==" {
		t.Errorf("PLAIN: %q %q %v", m, ilk, err)
	}
	for from, want := range map[string]string{"a@ornek.com": "ornek.com", "a@sunucu": "bekci"} {
		if got := Helo(from); got != want {
			t.Errorf("%s: %q", from, got)
		}
	}
}
