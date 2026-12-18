package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-132: SMART kuralı (süzgeçli ve süzgeçsiz), eski ajan, çizelge.
func TestSmartRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricSmart]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 5 {
		t.Fatalf("smart varsayılanı (1, 5 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricSmart, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricSmart, Mount: "nvme0", Threshold: 1, Minutes: 1, Active: true},
	})
	n := func(v int64) *int64 { return &v }
	with := func(d ...metrics.SmartDisk) metrics.Stats {
		st := cpu(1)
		l := append([]metrics.SmartDisk{}, d...)
		st.Smart = &l
		return st
	}
	sda := func(state string, realloc int64) metrics.SmartDisk {
		return metrics.SmartDisk{Name: "sda", State: state, Reallocated: n(realloc)}
	}
	nv := func(state string) metrics.SmartDisk { return metrics.SmartDisk{Name: "nvme0", State: state} }
	e.send(cpu(1))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
	}
	e.send(with(sda(metrics.SmartOK, 0), nv(metrics.SmartOK)))
	e.send(with(sda(metrics.SmartOK, 8), nv(metrics.SmartOK)))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("yalnız yeniden atanmış sektörde bildirim olmamalı: %+v", evs)
	}
	e.send(with(sda(metrics.SmartWarning, 8), nv(metrics.SmartOK)))
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "sda" || evs[0].Value != 1 {
		t.Fatalf("süzgeçsiz kural sda ile açılmalı: %+v", evs)
	}
	e.send(with(sda(metrics.SmartWarning, 8), nv(metrics.SmartFailed)))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "nvme0" {
		t.Fatalf("nvme0 süzgeçli kural açılmalı: %+v", evs)
	}
	e.send(with(sda(metrics.SmartOK, 8), nv(metrics.SmartOK)))
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
	var got []string
	for _, ev := range e.timelineKinds(EventSmartBad, EventSmartOK, EventSmartRealloc) {
		got = append(got, ev.Kind+":"+ev.Subject)
	}
	j := strings.Join(got, " ")
	if len(got) != 5 || !strings.Contains(j, "smart_realloc:sda") || !strings.Contains(j, "smart_bad:sda") || !strings.Contains(j, "smart_bad:nvme0") || !strings.Contains(j, "smart_ok:sda") || !strings.Contains(j, "smart_ok:nvme0") {
		t.Fatalf("çizelge: %v", got)
	}
}
