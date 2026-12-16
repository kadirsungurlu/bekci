package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestMonthlyDue(t *testing.T) {
	loc := time.UTC
	cases := []struct {
		now  time.Time
		last string
		want string
		due  bool
	}{
		{time.Date(2026, 12, 1, 7, 0, 0, 0, loc), "", "", false},
		{time.Date(2026, 12, 1, 9, 0, 0, 0, loc), "", "2026-11", true},
		{time.Date(2026, 12, 3, 23, 0, 0, 0, loc), "2026-11", "2026-11", false},
		{time.Date(2026, 12, 4, 9, 0, 0, 0, loc), "", "", false},
		{time.Date(2027, 1, 2, 9, 0, 0, 0, loc), "2026-11", "2026-12", true},
	}
	for _, c := range cases {
		p, due := monthlyDue(c.now, c.last)
		if due != c.due || (due && p != c.want) {
			t.Errorf("%v %q: %q %v", c.now, c.last, p, due)
		}
	}
}

// Aylık özet: kapalıyken gitmez; açıkken yöneticiye bir kez gider (dönem
// kaydı), içerikte genel uptime ve en düşük izleyici; deneme ucu isteyene.
func TestMonthlySummary(t *testing.T) {
	mail := newFakeMail()
	var srv *Server
	e := newEnv(t, func(s *Server) { s.mailer = mail.send; s.BaseURL = "https://uptime.test"; srv = s })
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("POST", "/api/settings/monthly-summary/test", nil, nil, 400) // sistem e-postası yok
	var smtp store.Notification
	e.mustDo("POST", "/api/notifications", map[string]any{"name": "Posta", "type": "email", "config": map[string]any{"host": "smtp.example.com", "from": "bekci@ornek.com", "to": "ops@ornek.com", "password": "x", "username": "u"}}, &smtp, 201)
	var settings store.AppSettings
	e.mustDo("GET", "/api/settings", nil, &settings, 200)
	settings.SystemMailChannelID = smtp.ID
	e.mustDo("PUT", "/api/settings", settings, nil, 200)
	e.mustDo("POST", "/api/settings/monthly-summary/test", nil, nil, 400) // hesapta e-posta yok
	e.mustDo("POST", "/api/auth/email", map[string]string{"password": "cok-gizli-sifre", "email": "kadir@ornek.com"}, nil, 200)

	var a, b store.Monitor
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Web", "type": "push", "interval": 60, "config": map[string]any{}}, &a, 201)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Veritabanı", "type": "push", "interval": 60, "config": map[string]any{}}, &b, 201)
	ctx := context.Background()
	// Push izleyicisi sinyal beklerken olay açabilir: durdurup kapat.
	for _, id := range []int64{a.ID, b.ID} {
		e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", id), nil, nil, 200)
		_, _ = srv.store.ResolveIncident(ctx, id, time.Now().Unix())
	}
	now := time.Now()
	from, _ := prevMonth(now)
	base := from.Add(48 * time.Hour).Unix()
	for i := int64(0); i < 10; i++ {
		ts := base + i*60
		_ = srv.store.RecordBeat(ctx, store.BeatUpdate{Beat: store.Beat{MonitorID: a.ID, Time: ts, Status: 1}})
		st := 1
		if i < 2 {
			st = 0
		}
		_ = srv.store.RecordBeat(ctx, store.BeatUpdate{Beat: store.Beat{MonitorID: b.ID, Time: ts, Status: st}})
	}
	if err := srv.store.OpenIncident(ctx, b.ID, base, "zaman aşımı"); err != nil {
		t.Fatal(err)
	}
	if _, err := srv.store.ResolveIncident(ctx, b.ID, base+120); err != nil {
		t.Fatal(err)
	}

	// Kapalıyken zaman gelse de gitmez.
	due := time.Date(now.Year(), now.Month(), 2, 9, 0, 0, 0, now.Location())
	srv.monthlyTick(ctx, due)
	if mail.count() != 0 {
		t.Fatal("kapalıyken özet gitmemeli")
	}
	settings.MonthlySummary = true
	e.mustDo("PUT", "/api/settings", settings, nil, 200)
	srv.monthlyTick(ctx, due)
	srv.monthlyTick(ctx, due.Add(time.Hour))
	if mail.count() != 1 {
		t.Fatalf("özet bir kez gitmeli, giden %d", mail.count())
	}
	m := mail.sent[0]
	if m.to != "kadir@ornek.com" || !strings.Contains(m.subject, "uptime") {
		t.Fatalf("alıcı/konu: %+v", m)
	}
	for _, want := range []string{"%90", "Veritabanı", "1 kesinti", "https://uptime.test"} {
		if !strings.Contains(m.text, want) {
			t.Fatalf("metinde %q yok:\n%s", want, m.text)
		}
	}
	if strings.Contains(m.text, "- Web:") {
		t.Fatalf("%%100 izleyici en düşükler listesinde olmamalı:\n%s", m.text)
	}
	// Deneme ucu her zaman gönderir.
	e.mustDo("POST", "/api/settings/monthly-summary/test", nil, nil, 200)
	if mail.count() != 2 {
		t.Fatal("deneme e-postası gitmeli")
	}
}
