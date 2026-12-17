package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

// ÜRÜN-104: saat kuralı yeni sunucuda etkin (1000 ms, 15 dk); alan gelmeyen
// eski ajanda değerlendirilmez; eşitlenmemiş saat her eşiği aşar.
func TestClockRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricClock]; !ok || !a.Active || a.Threshold != 1000 || a.Minutes != 15 {
		t.Fatalf("clock varsayılanı (1000 ms, 15 dk, etkin) yok: %+v", a)
	}
	last := func() point { h := e.svc.history[e.probe.ID]; return h[len(h)-1] }
	if _, ok := last().value(MetricClock, ""); ok {
		t.Fatal("eski örnekte saat değeri olmamalı")
	}
	clk := func(unsync bool, ms float64) metrics.Stats {
		st := cpu(1)
		st.ClockUnsync, st.ClockErrMs = &unsync, &ms
		return st
	}
	e.send(clk(false, 12))
	if v, ok := last().value(MetricClock, ""); !ok || v != 12 {
		t.Fatalf("eşitli saat değeri %v %v", v, ok)
	}
	e.send(clk(true, 300))
	if v, _ := last().value(MetricClock, ""); v != clockUnsyncMs {
		t.Fatalf("eşitlenmemiş saat %v, beklenen %v", v, clockUnsyncMs)
	}
	if lo, hi := ThresholdRange(MetricClock); lo != 1 || hi != clockUnsyncMs {
		t.Fatalf("eşik aralığı %v-%v", lo, hi)
	}
}
