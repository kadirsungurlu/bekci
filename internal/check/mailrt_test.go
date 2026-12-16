package check

import (
	"context"
	"encoding/json"
	"net"
	"net/textproto"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeMailbox SMTP ile gelen iletiyi gecikmeyle IMAP kutusuna koyan taklit.
type fakeMailbox struct {
	mu       sync.Mutex
	subjects map[string]string // uid -> konu
	deleted  []string
	next     int
	delay    time.Duration
	drop     bool // ileti hiç ulaşmaz
}

func (b *fakeMailbox) put(subject string) {
	time.AfterFunc(b.delay, func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		b.next++
		b.subjects[strconv.Itoa(b.next)] = subject
	})
}

func serve(t *testing.T, h func(tp *textproto.Conn)) int {
	t.Helper()
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			go func() { defer conn.Close(); h(textproto.NewConn(conn)) }()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

func (b *fakeMailbox) smtp(tp *textproto.Conn) {
	tp.PrintfLine("220 sahte smtp")
	for {
		l, err := tp.ReadLine()
		if err != nil {
			return
		}
		switch cmd := strings.ToUpper(strings.Fields(l + " x")[0]); cmd {
		case "EHLO", "HELO":
			tp.PrintfLine("250 tamam")
		case "MAIL", "RCPT":
			tp.PrintfLine("250 tamam")
		case "DATA":
			tp.PrintfLine("354 devam")
			lines, _ := tp.ReadDotLines()
			for _, x := range lines {
				if s, ok := strings.CutPrefix(x, "Subject: "); ok && !b.drop {
					b.put(s)
				}
			}
			tp.PrintfLine("250 kuyrukta")
		case "QUIT":
			tp.PrintfLine("221 hoscakal")
			return
		default:
			tp.PrintfLine("502 yok")
		}
	}
}

func (b *fakeMailbox) imap(tp *textproto.Conn) {
	tp.PrintfLine("* OK sahte imap")
	for {
		l, err := tp.ReadLine()
		if err != nil {
			return
		}
		tag, rest, _ := strings.Cut(l, " ")
		up := strings.ToUpper(rest)
		switch {
		case strings.HasPrefix(up, "LOGIN "):
			if rest != `LOGIN "ali" "gizli"` {
				tp.PrintfLine("%s NO [AUTHENTICATIONFAILED] hatali", tag)
				continue
			}
		case strings.HasPrefix(up, "UID SEARCH "):
			q := rest[strings.Index(up, "SUBJECT ")+9 : len(rest)-1]
			b.mu.Lock()
			var ids []string
			for uid, s := range b.subjects {
				if strings.Contains(s, q) {
					ids = append(ids, uid)
				}
			}
			b.mu.Unlock()
			tp.PrintfLine("* SEARCH %s", strings.Join(ids, " "))
		case strings.HasPrefix(up, "UID STORE "):
			b.mu.Lock()
			for _, uid := range strings.Split(strings.Fields(rest)[2], ",") {
				delete(b.subjects, uid)
				b.deleted = append(b.deleted, uid)
			}
			b.mu.Unlock()
		case up == "LOGOUT":
			tp.PrintfLine("* BYE")
			tp.PrintfLine("%s OK", tag)
			return
		}
		tp.PrintfLine("%s OK tamam", tag)
	}
}

func mailRTCfg(t *testing.T, b *fakeMailbox, pass string) json.RawMessage {
	raw, _ := json.Marshal(map[string]any{
		"smtp_host": "127.0.0.1", "smtp_port": serve(t, b.smtp), "smtp_security": "none",
		"from": "bekci@ornek.com", "to": "kutu@ornek.com",
		"imap_host": "127.0.0.1", "imap_port": serve(t, b.imap), "imap_security": "none",
		"imap_user": "ali", "imap_password": pass,
	})
	n, err := mailRTChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	return n
}

func TestMailRoundTrip(t *testing.T) {
	old := mailRTPoll
	mailRTPoll = 50 * time.Millisecond
	t.Cleanup(func() { mailRTPoll = old })

	b := &fakeMailbox{subjects: map[string]string{}, delay: 200 * time.Millisecond}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	r := mailRTChecker{}.Check(ctx, mailRTCfg(t, b, "gizli"))
	if !r.Up || r.PingMs < 200 || !strings.HasPrefix(r.Message, "İleti ") {
		t.Fatalf("up bekleniyordu: %+v", r)
	}
	assertEnglish(t, r.Message)
	b.mu.Lock()
	if len(b.subjects) != 0 || len(b.deleted) != 1 {
		t.Fatalf("ileti silinmedi: kalan %v silinen %v", b.subjects, b.deleted)
	}
	b.mu.Unlock()

	// Ulaşmayan ileti: zaman aşımında down.
	b2 := &fakeMailbox{subjects: map[string]string{}, drop: true}
	ctx2, cancel2 := context.WithTimeout(context.Background(), 400*time.Millisecond)
	defer cancel2()
	r = mailRTChecker{}.Check(ctx2, mailRTCfg(t, b2, "gizli"))
	if r.Up || !strings.Contains(r.Message, "ulaşmadı") {
		t.Fatalf("down bekleniyordu: %+v", r)
	}
	assertEnglish(t, r.Message)

	// Yanlış IMAP parolası: ileti gönderilmeden down.
	b3 := &fakeMailbox{subjects: map[string]string{}}
	r = mailRTChecker{}.Check(context.Background(), mailRTCfg(t, b3, "yanlis"))
	if r.Up || !strings.Contains(r.Message, "IMAP girişi reddedildi") {
		t.Fatalf("giriş reddi bekleniyordu: %+v", r)
	}
	assertEnglish(t, r.Message)
	time.Sleep(50 * time.Millisecond)
	if b3.next != 0 {
		t.Fatal("giriş reddinde ileti gönderilmemeli")
	}
}

func TestMailRTNormalize(t *testing.T) {
	base := map[string]any{"smtp_host": "smtp.ornek.com", "imap_host": "imap.ornek.com",
		"from": "a@ornek.com", "to": "b@ornek.com", "imap_user": "u", "imap_password": "p"}
	bad := []map[string]any{
		{"smtp_host": ""},
		{"from": "Ad <a@ornek.com>"},
		{"to": "yok"},
		{"imap_password": ""},
		{"smtp_security": "none", "smtp_user": "u"},
		{"folder": "INBOX\r\nA1 DELETE x"},
	}
	for _, d := range bad {
		m := map[string]any{}
		for k, v := range base {
			m[k] = v
		}
		for k, v := range d {
			m[k] = v
		}
		raw, _ := json.Marshal(m)
		if _, err := (mailRTChecker{}).Normalize(raw); err == nil {
			t.Errorf("hata bekleniyordu: %v", d)
		}
	}
	raw, _ := json.Marshal(base)
	n, err := mailRTChecker{}.Normalize(raw)
	if err != nil {
		t.Fatal(err)
	}
	var c MailRTConfig
	json.Unmarshal(n, &c)
	if c.SMTPPort != 587 || c.SMTPSecurity != "starttls" || c.IMAPPort != 993 || c.IMAPSecurity != "tls" || c.Folder != "INBOX" {
		t.Fatalf("varsayılanlar: %+v", c)
	}
}
