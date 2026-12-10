package notify

import (
	"context"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Ek kanal kaynağı (Pro müşteri kanalı): bağlı olmayan kanal da olayı alır,
// bağlı kanal iki kez almaz, mesh olayında kaynak çağrılmaz.
func TestExtraChannels(t *testing.T) {
	old := extraChannels
	t.Cleanup(func() { extraChannels = old })
	for _, bind := range []bool{false, true} {
		f := newRulesFixture(t, nil, bind)
		calls := 0
		extraChannels = []ExtraChannels{func(ctx context.Context, st *store.Store, ev Event) ([]store.Notification, error) {
			calls++
			if ev.MonitorID != f.m.ID {
				return nil, nil
			}
			ch, err := st.GetNotification(ctx, f.ch.ID)
			return []store.Notification{ch}, err
		}}
		inc, _ := f.st.StartIncident(context.Background(), f.m.ID, f.clock.Unix(), "HTTP 500")
		f.notify(KindDown, inc)
		if got := f.sink.events(); len(got) != 1 || got[0] != KindDown {
			t.Fatalf("bind=%v: ek kanal kesintiyi bir kez almalıydı: %v", bind, got)
		}
		f.d.Notify(Event{Kind: KindMesh, MeshProbes: []int64{1}, Time: f.clock})
		f.d.Wait(5e9)
		if calls != 1 {
			t.Fatalf("bind=%v: ek kaynak yalnız monitör olayında çağrılmalıydı: %d", bind, calls)
		}
	}
}
