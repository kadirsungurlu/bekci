package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-140: thin pool doluluğu kuralı (süzgeçli ve süzgeçsiz), eski ajan.
func TestLVMThinRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricLVMThin]; !ok || !a.Active || a.Threshold != 90 || a.Minutes != 5 {
		t.Fatalf("lvm_thin varsayılanı (90, 5 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricLVMThin, Threshold: 90, Minutes: 1, Active: true},
		{Metric: MetricLVMThin, Mount: "yedek", Threshold: 80, Minutes: 1, Active: true},
	})
	with := func(data, meta, yedek float64) metrics.Stats {
		st := cpu(1)
		l := []metrics.LVMThin{{Name: "pve/data", Data: data, Meta: meta}, {Name: "vg1/yedek", Data: yedek}}
		st.LVMThin = &l
		return st
	}
	e.send(cpu(1)) // eski ajan: değerlendirilmez
	e.send(with(50, 10, 10))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("eşik altında bildirim olmamalı: %+v", evs)
	}
	e.send(with(50, 95, 10)) // metadata dolu
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "pve/data" || evs[0].Value != 95 {
		t.Fatalf("süzgeçsiz kural pve/data ile açılmalı: %+v", evs)
	}
	e.send(with(50, 95, 85))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "yedek" || evs[0].Value != 85 {
		t.Fatalf("yedek süzgeçli kural (lv adı) açılmalı: %+v", evs)
	}
	e.send(with(40, 40, 40))
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
}
