package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-103: iowait/steal kuralları varsayılan pasif; alan gelmeyen eski ajanda
// değerlendirilmez, gelen ajanda eşik aşılınca olay açılır.
func TestIOWaitStealRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricIOWait]; !ok || a.Active || a.Threshold != 30 {
		t.Fatalf("iowait varsayılanı (30, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricSteal]; !ok || a.Active || a.Threshold != 20 {
		t.Fatalf("steal varsayılanı (20, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricIOWait, Threshold: 30, Minutes: 1, Active: true},
		{Metric: MetricSteal, Threshold: 20, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(95))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
		}
	}
	h := e.svc.history[e.probe.ID]
	if _, ok := h[len(h)-1].value(MetricIOWait, ""); ok {
		t.Fatal("eski örnekte iowait değeri olmamalı")
	}

	split := func(io, sl float64) metrics.Stats {
		st := cpu(10)
		st.IOWait, st.Steal = &io, &sl
		return st
	}
	fired := map[string]bool{}
	for range 3 {
		e.send(split(45, 25))
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricIOWait] || !fired[MetricSteal] {
		t.Fatalf("iowait ve steal olayı bekleniyordu: %v", fired)
	}
	if v, ok := e.svc.history[e.probe.ID][len(e.svc.history[e.probe.ID])-1].value(MetricSteal, ""); !ok || v != 25 {
		t.Fatalf("steal değeri %v %v", v, ok)
	}
}
