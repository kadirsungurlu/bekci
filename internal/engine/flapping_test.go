package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kararsızlık (ÜRÜN-114): pencerede FlapChanges değişimden sonra ara
// bildirimler bastırılır; pencere boyunca sakin kalınca son durum söylenenden
// farklıysa tek bildirim gider.
func TestFlapping(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, func(m *store.Monitor) { m.FlapChanges, m.FlapWindowMin = 3, 10 })
	r := f.runnerFor(t, m.ID)
	step := func(res check.Result) {
		f.clock = f.clock.Add(time.Minute)
		r.process(res)
	}
	step(up())
	step(down("x")) // 1: bildirilir
	step(up())      // 2: bildirilir
	step(down("x")) // 3: kararsız, bastırılır
	if !r.flap.on {
		t.Fatal("kararsız olmalı")
	}
	step(up())
	step(down("x"))
	if got := f.n.monitorKinds(m.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("ara bildirimler bastırılmalı: %v", got)
	}
	if openIncidents(t, f, m.ID) != 1 {
		t.Fatal("olay yine açılmalı")
	}
	// Pencere boyunca DOWN kalır: kararsızlık biter, son söylenen UP idi -> tek DOWN.
	for range 10 {
		step(down("x"))
	}
	if r.flap.on {
		t.Fatal("kararsızlık bitmeli")
	}
	got := f.n.monitorKinds(m.ID)
	if !equal(got, []string{notify.KindDown, notify.KindUp, notify.KindDown}) {
		t.Fatalf("sakinleşince tek DOWN: %v", got)
	}
	if last := f.n.last(m.ID); !strings.HasPrefix(last.Message, "Kararsızlık sona erdi (5 durum değişimi)") {
		t.Fatalf("ileti: %q", last.Message)
	}
	// Kararlı hâlde olağan davranış: düzelme bildirilir.
	step(up())
	if got := f.n.monitorKinds(m.ID); len(got) != 4 || got[3] != notify.KindUp {
		t.Fatalf("düzelme bildirilmeli: %v", got)
	}
}

// Sakinleşince son durum söylenenle aynıysa bildirim gitmez.
func TestFlappingCalmSameState(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, func(m *store.Monitor) { m.FlapChanges, m.FlapWindowMin = 3, 5 })
	r := f.runnerFor(t, m.ID)
	step := func(res check.Result) {
		f.clock = f.clock.Add(time.Minute)
		r.process(res)
	}
	step(up())
	step(down("x"))
	step(up())
	step(down("x")) // kararsız
	step(up())      // bastırılır; son söylenen UP
	for range 6 {
		step(up())
	}
	if r.flap.on {
		t.Fatal("kararsızlık bitmeli")
	}
	if got := f.n.monitorKinds(m.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("ek bildirim gitmemeli: %v", got)
	}
}

// 0 = kapalı: her değişim bildirilir.
func TestFlappingOff(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, nil)
	r := f.runnerFor(t, m.ID)
	for i := range 6 {
		f.clock = f.clock.Add(time.Minute)
		if i%2 == 0 {
			r.process(down("x"))
		} else {
			r.process(up())
		}
	}
	if got := f.n.monitorKinds(m.ID); len(got) != 6 {
		t.Fatalf("hepsi bildirilmeli: %v", got)
	}
}

func (n *fakeNotifier) last(id int64) notify.Event {
	n.mu.Lock()
	defer n.mu.Unlock()
	for i := len(n.events) - 1; i >= 0; i-- {
		if n.events[i].MonitorID == id {
			return n.events[i]
		}
	}
	return notify.Event{}
}
