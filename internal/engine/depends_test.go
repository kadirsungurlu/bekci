package engine

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// monitorKinds yalnız verilen monitörün bildirim türleri.
func (n *fakeNotifier) monitorKinds(id int64) []string {
	n.mu.Lock()
	defer n.mu.Unlock()
	var out []string
	for _, e := range n.events {
		if e.MonitorID == id {
			out = append(out, e.Kind)
		}
	}
	return out
}

func depEvents(t *testing.T, st *store.Store, incidentID int64) []string {
	t.Helper()
	evs, err := st.IncidentEvents(context.Background(), incidentID)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range evs {
		if e.Kind == store.EventDependency {
			out = append(out, e.Message)
		}
	}
	return out
}

func TestDependencySuppressesChild(t *testing.T) {
	f := newFixture(t)
	parent := f.monitor(t, func(m *store.Monitor) { m.Name = "yonlendirici" })
	child := f.monitor(t, func(m *store.Monitor) { m.Name = "site"; m.DependsOn = parent.ID })
	pr, cr := f.runnerFor(t, parent.ID), f.runnerFor(t, child.ID)
	step := func(r *runner, ok bool) {
		if ok {
			r.process(up())
		} else {
			r.process(down("zaman aşımı"))
		}
	}
	f.clock = f.clock.Add(time.Minute)
	step(pr, true)
	step(cr, true)

	// Üst düştü, sonra alt: alt olayı açılır, bildirimi gitmez.
	f.clock = f.clock.Add(time.Minute)
	step(pr, false)
	step(cr, false)
	if got := f.n.monitorKinds(child.ID); len(got) != 0 {
		t.Fatalf("alt monitör bildirimi bastırılmadı: %v", got)
	}
	if cr.incidentID == 0 {
		t.Fatal("alt monitörün olayı açılmadı")
	}
	if got := depEvents(t, f.st, cr.incidentID); len(got) != 1 || got[0] != "Üst monitör yonlendirici kapalı" {
		t.Fatalf("işlem geçmişi notu: %v", got)
	}
	// Kesinti sürerken de (hatırlatma dahil) bildirim yok; ikisi birlikte düzelince düzelme de yok.
	f.clock = f.clock.Add(time.Minute)
	step(cr, false)
	f.clock = f.clock.Add(time.Minute)
	step(pr, true)
	step(cr, true)
	if got := f.n.monitorKinds(child.ID); len(got) != 0 {
		t.Fatalf("bastırılmış kesintide bildirim gitti: %v", got)
	}
	if got := f.n.monitorKinds(parent.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("üst monitör bildirimleri: %v", got)
	}

	// Üst çalışırken alt düşerse normal bildirim.
	f.clock = f.clock.Add(time.Minute)
	step(cr, false)
	f.clock = f.clock.Add(time.Minute)
	step(cr, true)
	if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("üst çalışırken alt bildirimleri: %v", got)
	}
}

func TestDependencyParentRecoversFirst(t *testing.T) {
	f := newFixture(t)
	parent := f.monitor(t, func(m *store.Monitor) { m.Name = "yonlendirici" })
	child := f.monitor(t, func(m *store.Monitor) { m.Name = "site"; m.DependsOn = parent.ID })
	pr, cr := f.runnerFor(t, parent.ID), f.runnerFor(t, child.ID)
	f.clock = f.clock.Add(time.Minute)
	pr.process(up())
	cr.process(up())
	f.clock = f.clock.Add(time.Minute)
	pr.process(down("x"))
	cr.process(down("x"))
	// Üst düzeldi, alt hâlâ çalışmıyor: sorun artık alt monitörde, bildirim o an gider.
	f.clock = f.clock.Add(time.Minute)
	pr.process(up())
	cr.process(down("x"))
	f.clock = f.clock.Add(time.Minute)
	cr.process(up())
	if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("alt bildirimleri: %v", got)
	}
}

func TestDependencyParentPendingHolds(t *testing.T) {
	f := newFixture(t)
	parent := f.monitor(t, func(m *store.Monitor) { m.Name = "yonlendirici"; m.MaxRetries = 1 })
	child := f.monitor(t, func(m *store.Monitor) { m.Name = "site"; m.DependsOn = parent.ID })
	pr, cr := f.runnerFor(t, parent.ID), f.runnerFor(t, child.ID)
	f.clock = f.clock.Add(time.Minute)
	pr.process(up())
	cr.process(up())
	// Üst tekrar deniyor, alt DOWN: bildirim bekletilir; üst DOWN olunca bastırılır.
	f.clock = f.clock.Add(time.Minute)
	pr.process(down("x"))
	cr.process(down("x"))
	if got := f.n.monitorKinds(child.ID); len(got) != 0 {
		t.Fatalf("bekletilmedi: %v", got)
	}
	f.clock = f.clock.Add(time.Minute)
	pr.process(down("x"))
	cr.process(down("x"))
	if got := f.n.monitorKinds(child.ID); len(got) != 0 {
		t.Fatalf("bastırılmadı: %v", got)
	}
	if !cr.depMuted || cr.depHold {
		t.Fatalf("durum: hold=%v muted=%v", cr.depHold, cr.depMuted)
	}
}
