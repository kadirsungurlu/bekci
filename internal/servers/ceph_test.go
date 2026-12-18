package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestCephRule(t *testing.T) {
	c := metrics.Ceph{Health: "HEALTH_WARN", OSDs: 12, OSDUp: 10, Checks: []string{"OSD_DOWN", "PG_DEGRADED", "A", "B", "C"}}
	p := pointOf(0, &metrics.Stats{Ceph: &c}, nil)
	if v, ok := p.value(MetricCeph, ""); !ok || v != 1 {
		t.Fatalf("sağlık %v %v", v, ok)
	}
	if v, ok := p.value(MetricCeph, CephOSDDown); !ok || v != 2 {
		t.Fatalf("osd %v %v", v, ok)
	}
	if _, ok := pointOf(0, &metrics.Stats{}, nil).value(MetricCeph, ""); ok {
		t.Fatal("ceph yokken değer olmamalı")
	}
	h := []point{p}
	if s := alertMount(h, &store.ServerAlert{Metric: MetricCeph}); s != "HEALTH_WARN OSD_DOWN, PG_DEGRADED, A, B +1" {
		t.Fatalf("konu %q", s)
	}
	if s := alertMount(h, &store.ServerAlert{Metric: MetricCeph, Mount: CephOSDDown}); s != "osd_down 2/12" {
		t.Fatalf("osd konu %q", s)
	}
	if !CephFilterValid("") || !CephFilterValid(CephOSDDown) || CephFilterValid("x") {
		t.Fatal("süzgeç")
	}
}
