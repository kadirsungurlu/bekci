package servers

import (
	"context"
	"encoding/json"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestRestartCount(t *testing.T) {
	ev := func(subj string, delta int) store.TimelineEvent {
		d, _ := json.Marshal(map[string]int{"count": 10, "delta": delta})
		return store.TimelineEvent{Kind: EventContainerRestarted, Subject: subj, Data: d}
	}
	list := []store.TimelineEvent{
		ev("web", 2), ev("db", 1), ev("web", 3),
		{Kind: EventContainerRestarted, Subject: "db", Data: json.RawMessage(`{"count":4}`)}, // eski kayıt: delta yok = 1
		{Kind: EventContainerStopped, Subject: "web"},
	}
	if top, n := restartCount(list, ""); top != "web" || n != 5 {
		t.Fatalf("en çok: %q %d", top, n)
	}
	if top, n := restartCount(list, "db"); top != "db" || n != 2 {
		t.Fatalf("adlı: %q %d", top, n)
	}
	if top, n := restartCount(list, "yok"); top != "yok" || n != 0 {
		t.Fatalf("yok: %q %d", top, n)
	}
}

// Kural akışı: varsayılan 3 / 15 dk etkin; tek konteynerin pencere toplamı
// eşiğe ulaşınca olay (konu konteyner adı), pencere geçince düzelme.
func TestContainerRestartRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(10))
	e.notif.take()
	var rule *store.ServerAlert
	for _, a := range e.allRules() {
		if a.Metric == MetricContainerRestart {
			a := a
			rule = &a
		}
	}
	if rule == nil || !rule.Active || rule.Threshold != 3 || rule.Minutes != 15 {
		t.Fatalf("container_restart varsayılanı: %+v", rule)
	}
	id := e.getProbe().ID
	put := func(name string, delta int) {
		e.svc.timeline(context.Background(), timelineEvent(id, e.clock.Unix(), EventContainerRestarted, name, store.EventWarning, map[string]any{"count": 9, "delta": delta}))
	}
	put("web", 1)
	put("db", 1)
	e.send(cpu(10))
	if got := e.notif.take(); len(got) != 0 {
		t.Fatalf("eşik altı olay açmamalı: %v", kinds(got))
	}
	put("web", 2)
	e.send(cpu(10))
	got := e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerAlert || got[0].Metric != MetricContainerRestart || got[0].Mount != "web" {
		t.Fatalf("web olayı bekleniyordu: %+v", got)
	}
	for range 16 {
		e.send(cpu(10))
	}
	got = e.notif.take()
	if len(got) != 1 || got[0].Kind != notify.KindServerResolved || got[0].Mount != "web" {
		t.Fatalf("pencere geçince düzelme bekleniyordu: %+v", got)
	}
}
