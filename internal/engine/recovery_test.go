package engine

import (
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Düzelme onayı (ÜRÜN-113): DOWN'daki izleyici RecoveryRetries ek ardışık
// başarılı kontrol gelmeden UP sayılmaz; arada düşerse sayaç sıfırlanır.
func TestRecoveryRetries(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, func(m *store.Monitor) { m.RecoveryRetries = 2 })
	r := f.runnerFor(t, m.ID)
	step := func(res check.Result) {
		f.clock = f.clock.Add(time.Minute)
		r.process(res)
	}
	step(up())
	step(down("Zaman aşımı")) // DOWN, olay açılır
	if r.confirmed != store.StatusDown || openIncidents(t, f, m.ID) != 1 {
		t.Fatalf("DOWN olmalı: %d", r.confirmed)
	}
	step(up()) // 1/3
	if r.m.Status != store.StatusPending || !strings.HasPrefix(r.m.LastMessage, "Düzelme onaylanıyor (1/3)") {
		t.Fatalf("onay bekleniyor olmalı: %d %q", r.m.Status, r.m.LastMessage)
	}
	if !r.retrying() {
		t.Fatal("onay sırasında tekrar deneme aralığı kullanılmalı")
	}
	step(down("Zaman aşımı")) // sayaç sıfırlanır, hâlâ DOWN
	if r.recovers != 0 || r.m.Status != store.StatusDown {
		t.Fatalf("sayaç sıfırlanmalı: %d %d", r.recovers, r.m.Status)
	}
	step(up())
	step(up()) // 2/3
	if openIncidents(t, f, m.ID) != 1 {
		t.Fatal("onay bitmeden olay kapanmamalı")
	}
	step(up()) // 3. başarı: UP
	if r.confirmed != store.StatusUp || openIncidents(t, f, m.ID) != 0 {
		t.Fatalf("UP olmalı ve olay kapanmalı: %d", r.confirmed)
	}
	if got := f.n.monitorKinds(m.ID); !equal(got, []string{notify.KindDown, notify.KindUp}) {
		t.Fatalf("bildirimler: %v", got)
	}
	// UP iken başarılı kontrol onay beklemez.
	step(up())
	if r.m.Status != store.StatusUp {
		t.Fatalf("UP kalmalı: %d", r.m.Status)
	}
}

// 0 = eski davranış: ilk başarılı kontrolde UP.
func TestRecoveryRetriesZero(t *testing.T) {
	f := newFixture(t)
	m := f.monitor(t, nil)
	r := f.runnerFor(t, m.ID)
	f.clock = f.clock.Add(time.Minute)
	r.process(down("x"))
	f.clock = f.clock.Add(time.Minute)
	r.process(up())
	if r.confirmed != store.StatusUp {
		t.Fatalf("UP olmalı: %d", r.confirmed)
	}
}
