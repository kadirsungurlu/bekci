package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-129: healthcheck "unhealthy" kuralı yeni sunucuda etkin (1, 3 dk);
// adsız kural sağlıksız konteyner adlarını konu yapar, adlı kural yalnız
// o konteyneri izler; zaman çizelgesine unhealthy/healthy düşer; Docker
// yoksa değer yok.
func TestContainerHealthRule(t *testing.T) {
	e := newTestEnv(t)
	host := metrics.Host{Hostname: "cp1", Threads: 4, Docker: true}
	st := func(webHealth, dbHealth string) metrics.Stats {
		return withContainers(cpu(10),
			metrics.Container{ID: "web", Name: "web", State: "running", Health: webHealth},
			metrics.Container{ID: "db", Name: "db", State: "running", Health: dbHealth},
			metrics.Container{ID: "eski", Name: "eski", State: "exited"})
	}
	e.sendHost(host, st("healthy", ""))
	e.notif.take()
	if a, ok := e.rules()[MetricContainerHealth]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 3 {
		t.Fatalf("container_health varsayılanı (1, 3 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricContainerHealth, Threshold: 1, Minutes: 2, Active: true},
		{Metric: MetricContainerHealth, Threshold: 1, Minutes: 2, Active: true, Mount: "db"},
	})
	e.sendHost(host, st("healthy", ""))
	got := map[string]string{}
	for range 3 {
		e.sendHost(host, st("unhealthy", ""))
		for _, ev := range e.notif.take() {
			if ev.Kind != notify.KindServerAlert {
				t.Fatalf("beklenmeyen bildirim: %+v", ev)
			}
			got[ev.Metric+"/"+ev.Mount] = ev.Mount
		}
	}
	if len(got) != 1 || got[MetricContainerHealth+"/web"] != "web" {
		t.Fatalf("yalnız adsız kural web konusuyla açılmalı: %v", got)
	}
	var resolved []notify.Event
	for range 3 {
		e.sendHost(host, st("healthy", "starting"))
		resolved = append(resolved, e.notif.take()...)
	}
	if len(resolved) != 1 || resolved[0].Kind != notify.KindServerResolved || resolved[0].Mount != "web" {
		t.Fatalf("düzelme web adıyla bekleniyordu: %v", kinds(resolved))
	}
	var tl []string
	for _, ev := range e.timelineKinds(EventContainerUnhealthy, EventContainerHealthy) {
		tl = append(tl, ev.Kind+":"+ev.Subject)
	}
	j := strings.Join(tl, " ")
	if len(tl) != 2 || !strings.Contains(j, "container_unhealthy:web") || !strings.Contains(j, "container_healthy:web") {
		t.Fatalf("çizelge: %v", tl)
	}
	if _, ok := (point{}).value(MetricContainerHealth, ""); ok {
		t.Fatal("Docker'sız örnekte değer olmamalı")
	}
}

func TestHealthOfStatus(t *testing.T) {
	for in, want := range map[string]string{
		"Up 2 hours (unhealthy)":          "unhealthy",
		"Up 3 minutes (healthy)":          "healthy",
		"Up 5 seconds (health: starting)": "starting",
		"Up 2 days":                       "",
	} {
		if got := metrics.HealthOf(in); got != want {
			t.Errorf("%q: %q, beklenen %q", in, got, want)
		}
	}
}
