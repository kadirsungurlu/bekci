package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-142: kritik BMC sensörü kuralı (süzgeçli ve süzgeçsiz), eski ajan.
func TestIPMIRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricIPMI]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 2 {
		t.Fatalf("ipmi varsayılanı (1, 2 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricIPMI, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricIPMI, Mount: "ps", Threshold: 1, Minutes: 1, Active: true},
	})
	with := func(fan, ps string) metrics.Stats {
		st := cpu(1)
		v := 4200.0
		l := []metrics.IPMISensor{{Name: "FAN1", Value: &v, Unit: "RPM", Status: fan}, {Name: "PS2 Status", Status: ps}, {Name: "Inlet Temp", Status: "nc"}}
		st.IPMI = &l
		return st
	}
	e.send(cpu(1)) // eski ajan: değerlendirilmez
	e.send(with("ok", "ok"))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("nc ve ok sensörle bildirim olmamalı: %+v", evs)
	}
	e.send(with("cr", "ok"))
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "FAN1" || evs[0].Value != 1 {
		t.Fatalf("süzgeçsiz kural FAN1 ile açılmalı: %+v", evs)
	}
	e.send(with("cr", "nr"))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "ps" || evs[0].Value != 1 {
		t.Fatalf("ps süzgeçli kural açılmalı: %+v", evs)
	}
	e.send(with("ok", "ok"))
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
}

func TestIPMIFilterValid(t *testing.T) {
	for _, f := range []string{"FAN1", "CPU1 Temp", "PS", "+12V"} {
		if !IPMIFilterValid(f) {
			t.Fatalf("%q geçerli olmalı", f)
		}
	}
	for _, f := range []string{"", "  ", "a;b", "x\n"} {
		if IPMIFilterValid(f) {
			t.Fatalf("%q geçersiz olmalı", f)
		}
	}
}
