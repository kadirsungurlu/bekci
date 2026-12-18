package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-124: disk_busy ve disk_await kuralları varsayılan pasif; alan gelmeyen
// ajanda değerlendirilmez, gelen ajanda eşik aşılınca olay açılır.
func TestDiskBusyRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricDiskBusy]; !ok || a.Active || a.Threshold != 90 || a.Minutes != 10 {
		t.Fatalf("disk_busy varsayılanı (90, 10 dk, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricDiskAwait]; !ok || a.Active || a.Threshold != 100 || a.Minutes != 10 {
		t.Fatalf("disk_await varsayılanı (100, 10 dk, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricDiskBusy, Threshold: 90, Minutes: 1, Active: true},
		{Metric: MetricDiskAwait, Threshold: 100, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(95))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("alan göndermeyen ajanda bildirim olmamalı: %+v", evs)
		}
	}
	st := func(busy, await float64) metrics.Stats {
		s := cpu(10)
		s.DiskBusyPct, s.DiskAwaitMs, s.DiskBusyDev = &busy, &await, "sda"
		return s
	}
	fired := map[string]bool{}
	for range 3 {
		e.send(st(97, 250))
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricDiskBusy] || !fired[MetricDiskAwait] {
		t.Fatalf("disk_busy ve disk_await olayı bekleniyordu: %v", fired)
	}
	if unitOf(MetricDiskBusy) != "%" {
		t.Fatal("disk_busy birimi %")
	}
	if lo, hi := ThresholdRange(MetricDiskAwait); lo != 1 || hi != 100000 {
		t.Fatalf("disk_await aralığı %v-%v", lo, hi)
	}
}
