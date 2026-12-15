package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// /start sonrası bitti sinyalinde çalışma süresi ping olur; max_runtime_sec
// aşılınca "iş bitmedi" ile DOWN.
func TestPushStartRuntime(t *testing.T) {
	f := newFixture(t)
	f.e.now = time.Now
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := f.monitor(t, func(m *store.Monitor) {
		m.Type, m.Interval, m.PushToken = check.TypePush, 100000, "tok-start"
		m.Config = json.RawMessage(`{"max_runtime_sec":150}`)
	})
	if err := f.e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.e.PushStart(ctx, "yok"); err != ErrPushNotFound {
		t.Fatalf("bilinmeyen token: %v", err)
	}
	if err := f.e.PushStart(ctx, "tok-start"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(40 * time.Millisecond)
	if err := f.e.Push(ctx, "tok-start", true, "", -1); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "süre ölçülen UP", func() bool {
		got, _ := f.st.GetMonitor(ctx, m.ID)
		return got.Status == store.StatusUp && got.LastPingMs >= 40 && strings.HasPrefix(got.LastMessage, "Push alındı, çalışma süresi")
	})
	// Bitti sinyali süre dolmadan geldi: zamanlayıcı kapandı, DOWN olmamalı.
	time.Sleep(250 * time.Millisecond)
	if got, _ := f.st.GetMonitor(ctx, m.ID); got.Status != store.StatusUp {
		t.Fatalf("bitmiş iş için DOWN olmamalı: %d %q", got.Status, got.LastMessage)
	}
	// Yeni başlangıç, bitti sinyali yok: süre aşılınca DOWN.
	if err := f.e.PushStart(ctx, "tok-start"); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "iş bitmedi DOWN", func() bool {
		got, _ := f.st.GetMonitor(ctx, m.ID)
		return got.Status == store.StatusDown && strings.HasPrefix(got.LastMessage, "İş bitmedi")
	})
	if !f.e.pushStarted(m.ID).IsZero() {
		t.Fatal("başlangıç kaydı silinmeli")
	}
	cancel()
	f.e.Wait()
}
