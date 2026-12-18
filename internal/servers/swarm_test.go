package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

func TestSwarmRule(t *testing.T) {
	list := []metrics.SwarmService{
		{Name: "app_web", Desired: 3, Running: 1},
		{Name: "app_api", Desired: 2, Running: 2},
		{Name: "db", Desired: 1, Running: 0},
	}
	if n, v, ok := worstSwarm(list, ""); !ok || n != "app_web" || v != 2 {
		t.Fatalf("hepsi: %s %v %v", n, v, ok)
	}
	if n, v, ok := worstSwarm(list, "db"); !ok || n != "db" || v != 1 {
		t.Fatalf("db: %s %v", n, v)
	}
	if n, v, ok := worstSwarm(list, "app_a*"); !ok || n != "app_api" || v != 0 {
		t.Fatalf("önek: %s %v", n, v)
	}
	if _, _, ok := worstSwarm(list, "yok"); ok {
		t.Fatal("uyan yok")
	}
	p := pointOf(0, &metrics.Stats{Swarm: &list}, nil)
	if v, ok := p.value(MetricSwarm, ""); !ok || v != 2 {
		t.Fatalf("value %v %v", v, ok)
	}
	if _, ok := pointOf(0, &metrics.Stats{}, nil).value(MetricSwarm, ""); ok {
		t.Fatal("swarm yokken değer olmamalı")
	}
	for f, want := range map[string]bool{"web": true, "app_*": true, "a.b-c": true, "*": false, "": false, "a b": false, "a*b": false} {
		if SwarmFilterValid(f) != want {
			t.Errorf("%q", f)
		}
	}
}
