package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestUnitMatches(t *testing.T) {
	cases := []struct {
		f, n string
		ok   bool
	}{
		{"", "a.timer", true},
		{"nginx", "nginx.service", true},
		{"nginx.service", "nginx.service", true},
		{"nginx", "nginx.socket", false},
		{"backup-*", "backup-daily.timer", true},
		{"*.mount", "mnt-data.mount", true},
		{"*.mount", "nginx.service", false},
	}
	for _, c := range cases {
		if got := unitMatches(c.f, c.n); got != c.ok {
			t.Errorf("unitMatches(%q,%q)=%v", c.f, c.n, got)
		}
	}
	for _, f := range []string{"nginx.service", "backup-*", `a\x2db.mount`, "user@1000.service"} {
		if !UnitFilterValid(f) {
			t.Errorf("geçerli olmalı: %q", f)
		}
	}
	for _, f := range []string{"", "a b", "a/b", "[x", strings.Repeat("a", 200)} {
		if UnitFilterValid(f) {
			t.Errorf("geçersiz olmalı: %q", f)
		}
	}
}

// ÜRÜN-95: başarısız birim kuralı (süzgeçli ve süzgeçsiz), eski ajan, zaman çizelgesi.
func TestFailedUnitsRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1)) // varsayılan kurallar
	e.notif.take()
	if a, ok := e.rules()[MetricFailedUnits]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 5 {
		t.Fatalf("failed_units varsayılanı (1, 5 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricFailedUnits, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricFailedUnits, Mount: "nginx", Threshold: 1, Minutes: 1, Active: true},
	})
	with := func(units ...string) metrics.Stats {
		st := cpu(1)
		u := append([]string{}, units...)
		st.FailedUnits = &u
		return st
	}
	// Eski ajan: alan yok -> değerlendirilmez.
	e.send(cpu(1))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
	}
	e.send(with())
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("başarısız birim yokken bildirim: %+v", evs)
	}
	e.send(with("backup.timer"))
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "backup.timer" || evs[0].Value != 1 {
		t.Fatalf("süzgeçsiz kural backup.timer ile açılmalı: %+v", evs)
	}
	if txt := evs[0].Text(); !strings.Contains(txt, "backup.timer") || strings.Contains(txt, "%") {
		t.Errorf("metin: %q", txt)
	}
	e.send(with("backup.timer", "nginx.service"))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "nginx" {
		t.Fatalf("nginx süzgeçli kural açılmalı: %+v", evs)
	}
	e.send(with())
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
	// Zaman çizelgesi: yalnız servis dışı birimler (servisler envanterden gelir).
	tl := e.timelineKinds(EventUnitFailed, EventUnitRecovered)
	var got []string
	for _, ev := range tl {
		got = append(got, ev.Kind+":"+ev.Subject)
	}
	if len(tl) != 2 || !strings.Contains(strings.Join(got, " "), "unit_failed:backup.timer") || !strings.Contains(strings.Join(got, " "), "unit_recovered:backup.timer") {
		t.Fatalf("çizelge: %v", got)
	}
}
