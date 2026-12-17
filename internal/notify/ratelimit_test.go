package notify

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kanal hız sınırı (ÜRÜN-88): saatte 2 ileti; üçüncüde tek uyarı gider ve
// bildirim olay geçmişine "rate" olarak yazılır; dördüncüde uyarı tekrarlanmaz;
// pencere dönünce yeniden gider.
func TestRateLimit(t *testing.T) {
	f := newRulesFixture(t, func(n *store.Notification) { n.RatePerHour = 2 }, true)
	ctx := context.Background()
	var incs []int64
	for i := 0; i < 4; i++ {
		inc, _ := f.st.StartIncident(ctx, f.m.ID, f.clock.Unix(), "HTTP 500")
		incs = append(incs, inc)
		f.notify(KindDown, inc)
		f.st.ResolveIncident(ctx, f.m.ID, f.clock.Unix()+1)
		f.clock = f.clock.Add(time.Minute)
	}
	got := f.sink.events()
	if len(got) != 3 || got[0] != KindDown || got[1] != KindDown || got[2] != KindRateLimit {
		t.Fatalf("2 bildirim + 1 uyarı bekleniyordu: %v", got)
	}
	for i, inc := range incs[2:] {
		dd := f.deliveries(t, inc)
		if len(dd) != 1 || dd[0].Skipped != SkipRate {
			t.Fatalf("bastırılan %d kayıtları: %+v", i, dd)
		}
		if ok, _ := f.st.Delivered(ctx, inc, f.ch.ID, KindDown); !ok {
			t.Fatalf("bastırılan olay teslim edilmiş sayılmalı")
		}
	}
	f.clock = f.clock.Add(time.Hour)
	inc, _ := f.st.StartIncident(ctx, f.m.ID, f.clock.Unix(), "HTTP 500")
	f.notify(KindDown, inc)
	if got := f.sink.events(); len(got) != 4 || got[3] != KindDown {
		t.Fatalf("pencere dönünce gitmeliydi: %v", got)
	}
}
