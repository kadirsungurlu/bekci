package servers

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestNormalizePortList(t *testing.T) {
	for in, want := range map[string]string{
		"443":                                    "443",
		" 3306, 443 ,443/TCP":                    "443,3306",
		"53/udp,53":                              "53,53/udp",
		"8080/tcp, 22":                           "22,8080",
		"1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16": "1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16",
	} {
		if got, ok := NormalizePortList(in); !ok || got != want {
			t.Errorf("%q: %q %v, beklenen %q", in, got, ok, want)
		}
	}
	for _, in := range []string{"", " , ", "0", "65536", "http", "443/sctp", "-1", "1,2,3,4,5,6,7,8,9,10,11,12,13,14,15,16,17"} {
		if got, ok := NormalizePortList(in); ok {
			t.Errorf("%q geçersiz olmalıydı: %q", in, got)
		}
	}
	open := map[string]bool{"443/tcp": true, "53/udp": true}
	if got := missingPorts("53,53/udp,443,3306", open); len(got) != 2 || got[0] != "53" || got[1] != "3306" {
		t.Fatalf("eksikler: %v", got)
	}
}

// Kural akışı: envanter yokken karar yok; port minutes boyunca dinlemeyince
// olay (konu eksik portlar), port dönünce düzelme; bayat envanterde karar yok.
func TestPortListenRule(t *testing.T) {
	e := newTestEnv(t)
	e.setRules([]store.ServerAlert{{Metric: MetricPortListen, Mount: "443,3306", Threshold: 1, Minutes: 2, Active: true}})
	inv := func(ports ...int) {
		t.Helper()
		var list []metrics.InvPort
		for _, p := range ports {
			list = append(list, metrics.InvPort{Proto: "tcp", Addr: "0.0.0.0", Port: p})
		}
		if err := e.svc.IngestInventory(context.Background(), e.getProbe(), metrics.Inventory{Time: e.clock.Unix(), Ports: list}); err != nil {
			t.Fatal(err)
		}
	}
	for range 4 {
		e.send(cpu(10))
	}
	if got := e.notif.take(); len(got) != 0 {
		t.Fatalf("envanter yokken olay açılmamalı: %v", kinds(got))
	}
	inv(443)
	e.send(cpu(10))
	if got := e.notif.take(); len(got) != 0 {
		t.Fatalf("süre dolmadan olay açılmamalı: %v", kinds(got))
	}
	for range 3 {
		e.send(cpu(10))
	}
	got := e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerAlert || got[0].Metric != MetricPortListen || got[0].Mount != "3306" {
		t.Fatalf("3306 olayı bekleniyordu: %+v", got)
	}
	inv(22, 443, 3306)
	e.send(cpu(10))
	got = e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerResolved {
		t.Fatalf("düzelme bekleniyordu: %+v", got)
	}
	// Bayat envanter: port kaybolsa da (eski kayıt) karar verilmez.
	inv(443)
	e.clock = e.clock.Add(3 * time.Hour)
	for range 4 {
		e.send(cpu(10))
	}
	if got := e.notif.take(); len(got) != 0 {
		t.Fatalf("bayat envanterde olay açılmamalı: %v", kinds(got))
	}
}
