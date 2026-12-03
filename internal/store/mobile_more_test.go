package store

import (
	"context"
	"encoding/json"
	"testing"
)

// Mobil "Daha fazla": 14 günlük kanal dilimleri ve kanal aç/kapat (P6/P7).
func TestChannelSendDaysAndActive(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	n := Notification{Name: "k", Type: "webhook", Config: json.RawMessage(`{"url":"http://x","secret":"s"}`), Active: true}
	if err := s.CreateNotification(ctx, &n, false); err != nil {
		t.Fatal(err)
	}
	now := int64(1_800_000_000)
	for _, c := range []struct {
		at  int64
		err string
	}{{now - 60, ""}, {now - 60, "hata"}, {now - 3*86400 - 7200, ""}, {now - 20*86400, ""}} {
		if err := s.SetChannelSend(ctx, n.ID, c.at, c.err); err != nil {
			t.Fatal(err)
		}
	}
	sent, failed, err := s.ChannelSendDays(ctx, now, 14)
	if err != nil {
		t.Fatal(err)
	}
	if got := sent[n.ID]; len(got) != 14 || got[13] != 2 || got[10] != 1 || failed[n.ID][13] != 1 || got[0] != 0 {
		t.Fatalf("dilimler: %v %v", got, failed[n.ID])
	}
	if err := s.SetNotificationActive(ctx, n.ID, false, now); err != nil {
		t.Fatal(err)
	}
	g, _ := s.GetNotification(ctx, n.ID)
	if g.Active || string(g.Config) != string(n.Config) {
		t.Fatalf("aktif: %+v", g)
	}
	if err := s.SetNotificationActive(ctx, 9999, true, now); err != ErrNotFound {
		t.Fatalf("yok: %v", err)
	}
}
