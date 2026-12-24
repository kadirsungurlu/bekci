// Package smtpauth bildirim e-postası ile e-posta gidiş-dönüş izleyicisinin
// ortak SMTP girişi ve EHLO adı.
package smtpauth

import (
	"errors"
	"net/smtp"
	"slices"
	"strings"
)

type auth struct {
	user, pass, host string
	step             int
	plain            smtp.Auth
}

// New PLAIN, sunucu onu sunmayıp LOGIN sunuyorsa (Exchange, Microsoft 365)
// LOGIN ile girer. Parola yalnız TLS üstünden gider. Dönen değer tek
// bağlantıda kullanılır.
func New(user, pass, host string) smtp.Auth {
	return &auth{user: user, pass: pass, host: host}
}

func (a *auth) Start(s *smtp.ServerInfo) (string, []byte, error) {
	has := func(m string) bool {
		return slices.ContainsFunc(s.Auth, func(x string) bool { return strings.EqualFold(x, m) })
	}
	if has("PLAIN") || !has("LOGIN") {
		a.plain = smtp.PlainAuth("", a.user, a.pass, a.host)
		return a.plain.Start(s)
	}
	if !s.TLS {
		return "", nil, errors.New("unencrypted connection")
	}
	return "LOGIN", nil, nil
}

// Next LOGIN: sunucu önce kullanıcı adını, sonra parolayı sorar.
func (a *auth) Next(fromServer []byte, more bool) ([]byte, error) {
	if a.plain != nil {
		return a.plain.Next(fromServer, more)
	}
	if !more {
		return nil, nil
	}
	a.step++
	switch a.step {
	case 1:
		return []byte(a.user), nil
	case 2:
		return []byte(a.pass), nil
	}
	return nil, errors.New("unexpected server challenge")
}

// Helo EHLO adı: bazı sunucular tam alan adı olmayan EHLO'yu (Go varsayılanı
// "localhost") reddeder, bu yüzden gönderenin alan adı kullanılır.
func Helo(from string) string {
	if d := from[strings.LastIndexByte(from, '@')+1:]; strings.Contains(d, ".") {
		return d
	}
	return "bekci"
}
