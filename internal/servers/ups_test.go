package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-139: UPS akü modu kuralı (süzgeçli ve süzgeçsiz), eski ajan, çizelge.
func TestUPSRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricUPS]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 1 {
		t.Fatalf("ups varsayılanı (1, 1 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricUPS, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricUPS, Mount: "ofis", Threshold: 1, Minutes: 1, Active: true},
	})
	with := func(u ...metrics.UPS) metrics.Stats {
		st := cpu(1)
		l := append([]metrics.UPS{}, u...)
		st.UPS = &l
		return st
	}
	rack := func(ob, lb bool) metrics.UPS { return metrics.UPS{Name: "rack", Source: "nut", OnBattery: ob, LowBattery: lb} }
	ofis := func(ob bool) metrics.UPS { return metrics.UPS{Name: "ofis", Source: "apcupsd", OnBattery: ob} }
	e.send(cpu(1))
	e.send(with(rack(false, false), ofis(false)))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("şebekedeyken bildirim olmamalı: %+v", evs)
	}
	e.send(with(rack(true, false), ofis(false)))
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "rack" || evs[0].Value != 1 {
		t.Fatalf("süzgeçsiz kural rack ile açılmalı: %+v", evs)
	}
	e.send(with(rack(true, true), ofis(true)))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "ofis" {
		t.Fatalf("ofis süzgeçli kural açılmalı: %+v", evs)
	}
	e.send(with(rack(false, false), ofis(false)))
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
	var got []string
	for _, ev := range e.timelineKinds(EventUPSBattery, EventUPSOnline) {
		got = append(got, ev.Kind+":"+ev.Subject)
	}
	j := strings.Join(got, " ")
	if len(got) != 4 || !strings.Contains(j, "ups_battery:rack") || !strings.Contains(j, "ups_battery:ofis") || !strings.Contains(j, "ups_online:rack") || !strings.Contains(j, "ups_online:ofis") {
		t.Fatalf("çizelge: %v", got)
	}
}
