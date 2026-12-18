package engine

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestCertChangeNotable(t *testing.T) {
	now := time.Date(2026, 12, 18, 0, 0, 0, 0, time.UTC)
	day := int64(86400)
	prev := store.CertSeen{FP: "a", Issuer: "Let's Encrypt", NotAfter: now.Unix() + 20*day}
	renew := store.CertSeen{FP: "b", Issuer: "Let's Encrypt", NotAfter: now.Unix() + 90*day}
	cases := []struct {
		name       string
		mode       string
		prev, next store.CertSeen
		want       bool
	}{
		{"olağan yenileme", "unexpected", prev, renew, false},
		{"any her yenilemede", "any", prev, renew, true},
		{"veren değişti", "unexpected", prev, store.CertSeen{FP: "c", Issuer: "Evil CA", NotAfter: renew.NotAfter}, true},
		{"erken değişim", "unexpected", store.CertSeen{FP: "a", Issuer: "Let's Encrypt", NotAfter: now.Unix() + 60*day}, renew, true},
	}
	for _, c := range cases {
		if got := certChangeNotable(c.mode, c.prev, c.next, now); got != c.want {
			t.Errorf("%s: %v, beklenen %v", c.name, got, c.want)
		}
	}
	if s := certSummary(store.CertSeen{FP: "0123456789abcdef0123", Issuer: "R3", NotAfter: now.Unix()}); s != "R3, 2026-12-18, SHA-256 0123456789abcdef" {
		t.Errorf("özet: %q", s)
	}
}

func TestCertChangeStep(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, func(m *store.Monitor) { m.Config = json.RawMessage(`{"cert_change":"unexpected"}`) })
	r := f.runnerFor(t, m.ID)
	step := func(r *runner, fp, issuer string, days int) {
		f.clock = f.clock.Add(time.Minute)
		res := up()
		res.Cert = &check.CertInfo{FP: fp, Issuer: issuer, NotAfter: f.clock.Add(time.Duration(days) * 24 * time.Hour)}
		r.process(res)
	}
	step(r, "aa", "LE", 200) // taban
	step(r, "aa", "LE", 200)
	if len(f.n.kinds()) != 0 {
		t.Fatalf("taban için bildirim gitmemeli: %v", f.n.kinds())
	}
	step(r, "bb", "LE", 290) // eski sertifikanın 200 günü varken değişti
	if got := f.n.kinds(); len(got) != 1 || got[0] != notify.KindContentChange || !f.n.events[0].CertChanged {
		t.Fatalf("sertifika değişikliği bildirimi bekleniyordu: %v", got)
	}
	if ev := f.n.events[0]; ev.Title() != "site: SSL sertifikası değişti" || ev.ContentOld == "" || ev.ContentNew == "" {
		t.Errorf("olay: %+v", ev)
	}
	step(r, "aa", "LE", 200) // CDN kenarı: görülmüş sertifika
	step(r, "cc", "Evil", 300)
	if len(f.n.kinds()) != 2 {
		t.Fatalf("görülen sertifika sessiz, yeni veren bildirilmeli: %v", f.n.kinds())
	}
	step(f.runnerFor(t, m.ID), "bb", "LE", 290) // yeniden başlatma: geçmiş veritabanından
	if len(f.n.kinds()) != 2 {
		t.Fatalf("yeniden başlatmada görülen sertifika bildirilmemeli: %v", f.n.kinds())
	}
	if list, err := f.st.CertSeenList(context.Background(), m.ID); err != nil || len(list) != 3 || list[0].FP != "cc" {
		t.Fatalf("kayıt: %+v %v", list, err)
	}
	// Kapalı monitörde hiçbir şey yazılmaz.
	off := f.monitor(t, nil)
	ro := f.runnerFor(t, off.ID)
	step(ro, "aa", "LE", 200)
	step(ro, "dd", "Evil", 200)
	if list, _ := f.st.CertSeenList(context.Background(), off.ID); len(list) != 0 || len(f.n.kinds()) != 2 {
		t.Fatalf("kapalıyken: %v %v", list, f.n.kinds())
	}
}
