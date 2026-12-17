package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-117: PSI kuralları varsayılan pasif; alan gelmeyen ajanda
// değerlendirilmez, gelen ajanda eşik aşılınca olay açılır.
func TestPSIRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricPSIMem]; !ok || a.Active || a.Threshold != 10 || a.Minutes != 10 {
		t.Fatalf("psi_mem varsayılanı (10, 10 dk, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricPSIIO]; !ok || a.Active || a.Threshold != 20 {
		t.Fatalf("psi_io varsayılanı (20, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricPSIMem, Threshold: 10, Minutes: 1, Active: true},
		{Metric: MetricPSIIO, Threshold: 20, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(95))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("PSI göndermeyen ajanda bildirim olmamalı: %+v", evs)
		}
	}
	psi := func(m, io float64) metrics.Stats {
		st := cpu(10)
		st.PSIMem, st.PSIIO = &m, &io
		return st
	}
	fired := map[string]bool{}
	for range 3 {
		e.send(psi(35, 50))
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricPSIMem] || !fired[MetricPSIIO] {
		t.Fatalf("psi_mem ve psi_io olayı bekleniyordu: %v", fired)
	}
	h := e.svc.history[e.probe.ID]
	if v, ok := h[len(h)-1].value(MetricPSIIO, ""); !ok || v != 50 {
		t.Fatalf("psi_io değeri %v %v", v, ok)
	}
}
