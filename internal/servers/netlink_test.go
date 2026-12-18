package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-130: net_link varsayılanı pasif; adsız kural bağlantısı düşen
// arayüzleri konu yapar, adlı kural yalnız o arayüzü izler; çizelgeye
// düştü/geldi/hız değişti yazılır; eski ajanda değer yok.
func TestNetLinkRule(t *testing.T) {
	e := newTestEnv(t)
	host := metrics.Host{Hostname: "web1", Threads: 4}
	st := func(eth0Up bool, eth0Speed int) metrics.Stats {
		s := cpu(10)
		l := []metrics.NetLink{{Name: "eth0", Up: eth0Up, SpeedMbps: eth0Speed}, {Name: "eth1", Up: true, SpeedMbps: 1000}}
		s.NetLinks = &l
		return s
	}
	e.sendHost(host, st(true, 1000))
	e.notif.take()
	if a, ok := e.rules()[MetricNetLink]; !ok || a.Active || a.Threshold != 1 || a.Minutes != 2 {
		t.Fatalf("net_link varsayılanı (1, 2 dk, pasif) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricNetLink, Threshold: 1, Minutes: 2, Active: true},
		{Metric: MetricNetLink, Threshold: 1, Minutes: 2, Active: true, Mount: "eth1"},
	})
	e.sendHost(host, st(true, 100)) // hız düştü
	got := map[string]string{}
	for range 3 {
		e.sendHost(host, st(false, 0))
		for _, ev := range e.notif.take() {
			if ev.Kind != notify.KindServerAlert {
				t.Fatalf("beklenmeyen bildirim: %+v", ev)
			}
			got[ev.Metric+"/"+ev.Mount] = ev.Mount
		}
	}
	if len(got) != 1 || got[MetricNetLink+"/eth0"] != "eth0" {
		t.Fatalf("yalnız adsız kural eth0 konusuyla açılmalı: %v", got)
	}
	var resolved []notify.Event
	for range 3 {
		e.sendHost(host, st(true, 1000))
		resolved = append(resolved, e.notif.take()...)
	}
	if len(resolved) != 1 || resolved[0].Kind != notify.KindServerResolved || resolved[0].Mount != "eth0" {
		t.Fatalf("düzelme eth0 adıyla bekleniyordu: %v", kinds(resolved))
	}
	var tl []string
	for _, ev := range e.timelineKinds(EventNetLinkDown, EventNetLinkUp, EventNetLinkSpeed) {
		tl = append(tl, ev.Kind+":"+ev.Subject)
	}
	j := strings.Join(tl, " ")
	if len(tl) != 3 || !strings.Contains(j, "net_link_speed:eth0") || !strings.Contains(j, "net_link_down:eth0") || !strings.Contains(j, "net_link_up:eth0") {
		t.Fatalf("çizelge: %v", tl)
	}
	if _, ok := (point{}).value(MetricNetLink, ""); ok {
		t.Fatal("eski ajanda değer olmamalı")
	}
	if LinkFilterValid("eth0;rm") || LinkFilterValid(" eth0") || !LinkFilterValid("enp3s0f1.100") || !LinkFilterValid("Ethernet 2") || !LinkFilterValid("Yerel Ağ Bağlantısı") {
		t.Fatal("LinkFilterValid")
	}
}
