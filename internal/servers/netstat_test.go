package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-110: conntrack / TCP yeniden iletim kuralları varsayılan pasif; alan
// gelmeyen eski ajanda değerlendirilmez, gelen ajanda eşik aşılınca olay açılır.
func TestConntrackRetransRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricConntrack]; !ok || a.Active || a.Threshold != 80 {
		t.Fatalf("conntrack varsayılanı (80, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricTCPRetrans]; !ok || a.Active || a.Threshold != 5 {
		t.Fatalf("tcp_retrans varsayılanı (5, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricConntrack, Threshold: 80, Minutes: 1, Active: true},
		{Metric: MetricTCPRetrans, Threshold: 5, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(10))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
		}
	}
	withNet := func(ct, re float64) metrics.Stats {
		st := cpu(10)
		st.ConntrackPct, st.TCPRetrans = &ct, &re
		return st
	}
	fired := map[string]bool{}
	for range 3 {
		e.send(withNet(92, 7.5))
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricConntrack] || !fired[MetricTCPRetrans] {
		t.Fatalf("conntrack ve tcp_retrans olayı bekleniyordu: %v", fired)
	}
}

// ÜRÜN-115: ağ arayüzü hata/düşürme kuralları varsayılan pasif; gelen ajanda
// eşik aşılınca olay açılır.
func TestNetErrRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricNetErr]; !ok || a.Active || a.Threshold != 10 {
		t.Fatalf("net_err varsayılanı (10, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricNetDrop]; !ok || a.Active || a.Threshold != 100 {
		t.Fatalf("net_drop varsayılanı (100, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricNetErr, Threshold: 10, Minutes: 1, Active: true},
		{Metric: MetricNetDrop, Threshold: 100, Minutes: 1, Active: true},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		e.send(cpu(10))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
		}
	}
	fired := map[string]bool{}
	for range 3 {
		st := cpu(10)
		er, dr := 25.0, 50.0
		st.NetErrPS, st.NetDropPS = &er, &dr
		e.send(st)
		for _, ev := range e.notif.take() {
			fired[ev.Metric] = true
		}
	}
	if !fired[MetricNetErr] || fired[MetricNetDrop] {
		t.Fatalf("yalnız net_err olayı bekleniyordu: %v", fired)
	}
}
