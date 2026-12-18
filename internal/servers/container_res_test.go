package servers

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-126: konteyner bellek/CPU kuralları varsayılan pasif; adsız kural en
// yüklü konteyneri olayın konusu yapar, adlı kural yalnız o konteyneri izler,
// sınır yoksa bellek toplam RAM'e göre, duran konteyner sayılmaz.
func TestContainerResourceRules(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	e.send(cpu(1))
	e.notif.take()
	r := e.rules()
	if a, ok := r[MetricContainerMem]; !ok || a.Active || a.Threshold != 90 || a.Minutes != 5 {
		t.Fatalf("container_mem varsayılanı (90, 5 dk, pasif) yok: %+v", a)
	}
	if a, ok := r[MetricContainerCPU]; !ok || a.Active || a.Threshold != 90 || a.Minutes != 10 {
		t.Fatalf("container_cpu varsayılanı (90, 10 dk, pasif) yok: %+v", a)
	}
	if _, err := e.st.ReplaceServerAlerts(ctx, e.probe.ID, []store.ServerAlert{
		{Metric: MetricContainerMem, Threshold: 90, Minutes: 1, Active: true},
		{Metric: MetricContainerCPU, Threshold: 50, Minutes: 1, Active: true, Mount: "db"},
	}, e.clock.Unix()); err != nil {
		t.Fatal(err)
	}
	st := func(webMem, dbCPU float64) metrics.Stats {
		s := cpu(10)
		s.MemTotal = 1000
		s.Containers = []metrics.Container{
			{Name: "web", Mem: uint64(webMem * 10), State: "running", CPU: 90}, // sınırsız: toplam RAM'e göre
			{Name: "db", Mem: 50, MemLimit: 100, State: "running", CPU: dbCPU}, // %50
			{Name: "eski", Mem: 990, MemLimit: 1000, State: "exited", CPU: 99}, // duruyor: sayılmaz
		}
		return s
	}
	for range 3 {
		e.send(st(40, 10))
		if evs := e.notif.take(); len(evs) != 0 {
			t.Fatalf("eşik altında bildirim olmamalı: %+v", evs)
		}
	}
	got := map[string]string{}
	for range 3 {
		e.send(st(95, 80))
		for _, ev := range e.notif.take() {
			got[ev.Metric] = ev.Mount
		}
	}
	if got[MetricContainerMem] != "web" || got[MetricContainerCPU] != "db" {
		t.Fatalf("olay konusu web (bellek) ve db (CPU) bekleniyordu: %v", got)
	}
	resolved := map[string]string{}
	for range 4 {
		e.send(st(20, 5))
		for _, ev := range e.notif.take() {
			resolved[ev.Metric] = ev.Mount
		}
	}
	if resolved[MetricContainerMem] != "web" || resolved[MetricContainerCPU] != "db" {
		t.Fatalf("düzelme bildirimi aynı konteyner adıyla bekleniyordu: %v", resolved)
	}
	if v, ok := (point{}).value(MetricContainerMem, ""); ok {
		t.Fatalf("konteynersiz örnekte değer olmamalı: %v", v)
	}
	if unitOf(MetricContainerCPU) != "%" {
		t.Fatal("container_cpu birimi %")
	}
}
