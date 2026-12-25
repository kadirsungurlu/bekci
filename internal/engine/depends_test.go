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

// Bastırılmış kesinti sürerken panel yeniden başlarsa (ya da monitör
// düzenlenip runner yenilenirse) bastırma unutulmaz.
func TestDependencySurvivesRestart(t *testing.T) {
	setup := func(t *testing.T, parentRetries int) (*fixture, store.Monitor, store.Monitor, *runner, *runner) {
		f := newFixture(t)
		parent := f.monitor(t, func(m *store.Monitor) { m.Name = "yonlendirici"; m.MaxRetries = parentRetries })
		child := f.monitor(t, func(m *store.Monitor) { m.Name = "site"; m.DependsOn = parent.ID })
		pr, cr := f.runnerFor(t, parent.ID), f.runnerFor(t, child.ID)
		f.clock = f.clock.Add(time.Minute)
		pr.process(up())
		cr.process(up())
		f.clock = f.clock.Add(time.Minute)
		pr.process(down("x"))
		cr.process(down("x"))
		if got := f.n.monitorKinds(child.ID); len(got) != 0 {
			t.Fatalf("bastırılmadı: %v", got)
		}
		f.clock = f.clock.Add(time.Minute)
		return f, parent, child, f.runnerFor(t, parent.ID), f.runnerFor(t, child.ID)
	}

	t.Run("birlikte düzelir", func(t *testing.T) {
		f, _, child, pr, cr := setup(t, 0)
		pr.process(up())
		cr.process(up())
		if got := f.n.monitorKinds(child.ID); len(got) != 0 {
			t.Fatalf("kesintisi bildirilmemiş olayın düzelmesi bildirildi: %v", got)
		}
	})
	t.Run("önce üst düzelir", func(t *testing.T) {
		f, _, child, pr, cr := setup(t, 0)
		pr.process(up())
		cr.process(down("x"))
		if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown}) {
			t.Fatalf("gecikmiş kesinti bildirimi gitmedi: %v", got)
		}
		// Bildirim gittikten sonraki yeniden başlatma onu yinelemez.
		cr = f.runnerFor(t, child.ID)
		f.clock = f.clock.Add(time.Minute)
		cr.process(down("x"))
		cr.process(up())
		if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
			t.Fatalf("ikinci yeniden başlatma sonrası: %v", got)
		}
	})
	t.Run("bekletilen", func(t *testing.T) {
		f, _, child, pr, cr := setup(t, 1)
		pr.process(up())
		cr.process(down("x"))
		if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown}) {
			t.Fatalf("bekletilen bildirim gitmedi: %v", got)
		}
	})
	t.Run("bağ kaldırılır", func(t *testing.T) {
		f, _, child, _, _ := setup(t, 0)
		m, err := f.st.GetMonitor(context.Background(), child.ID)
		if err != nil {
			t.Fatal(err)
		}
		m.DependsOn = 0
		if err := f.st.UpdateMonitor(context.Background(), &m, nil, false); err != nil {
			t.Fatal(err)
		}
		cr := f.runnerFor(t, child.ID)
		cr.process(down("x"))
		if got := f.n.monitorKinds(child.ID); !equal(got, []string{notify.KindDown}) {
			t.Fatalf("bağ kalkınca bildirim gitmedi: %v", got)
		}
		for _, msg := range depEvents(t, f.st, cr.incidentID) {
			if msg != "Üst monitör yonlendirici kapalı" {
				t.Fatalf("işlem geçmişinde üst monitörün adı yok: %q", msg)
			}
		}
	})
}
