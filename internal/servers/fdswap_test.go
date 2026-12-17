package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-118: fd ve swap_io kuralları varsayılan pasif; alan gelmeyen ajanda
// değerlendirilmez, gelen ajanda eşik aşılınca olay açılır (swap_io = giriş+çıkış).
func TestFDSwapRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricFD]; !ok || a.Active || a.Threshold != 80 || a.Minutes != 5 {
		t.Fatalf("fd varsayılanı (80, 5 dk, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricSwapIO]; !ok || a.Active || a.Threshold != 1000 || a.Minutes != 10 {
		t.Fatalf("swap_io varsayılanı (1000, 10 dk, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricFD, Threshold: 80, Minutes: 1, Active: true},
		{Metric: MetricSwapIO, Threshold: 1000, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(95))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("alan göndermeyen ajanda bildirim olmamalı: %+v", evs)
		}
	}
	st := func(fd, in, out float64) metrics.Stats {
		s := cpu(10)
		s.FDPct, s.SwapInPS, s.SwapOutPS = &fd, &in, &out
		return s
	}
	fired := map[string]bool{}
	for range 3 {
		e.send(st(91, 600, 500))
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricFD] || !fired[MetricSwapIO] {
		t.Fatalf("fd ve swap_io olayı bekleniyordu: %v", fired)
	}
	h := e.svc.history[e.probe.ID]
	if v, ok := h[len(h)-1].value(MetricSwapIO, ""); !ok || v != 1100 {
		t.Fatalf("swap_io değeri %v %v", v, ok)
	}
	if unitOf(MetricFD) != "%" {
		t.Fatal("fd birimi %")
	}
}
