package notify

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
	"github.com/kadirsungurlu/bekci/internal/store/storetest"
)

// Main'in görmediği kesintinin "düzeldi" bildirimi (MeshFallback) yalnız yedek
// kanallara gider: alarmı onlar almıştı.
func TestMeshFallbackResolvedChannels(t *testing.T) {
	st := storetest.Open(t, time.UTC)
	ctx := context.Background()
	var fb, plain atomic.Int32
	srvFB := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { fb.Add(1) }))
	defer srvFB.Close()
	srvPlain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { plain.Add(1) }))
	defer srvPlain.Close()
	a := store.Notification{Name: "Yedek", Type: "webhook", Active: true, Fallback: true,
		Config: json.RawMessage(`{"url":"` + srvFB.URL + `"}`)}
	b := store.Notification{Name: "Olağan", Type: "webhook", Active: true, IsDefault: true,
		Config: json.RawMessage(`{"url":"` + srvPlain.URL + `"}`)}
	for _, n := range []*store.Notification{&a, &b} {
		if err := st.CreateNotification(ctx, n, false); err != nil {
			t.Fatal(err)
		}
	}
	d := NewDispatcher(st, slog.New(slog.NewTextHandler(io.Discard, nil)))
	d.retryDelays = nil
	d.Notify(Event{Kind: KindMeshResolved, MonitorType: "probe", Time: time.Now(), Downtime: 5 * time.Minute, MeshFallback: true})
	d.Wait(5 * time.Second)
	if fb.Load() != 1 || plain.Load() != 0 {
		t.Fatalf("yedek=%d olağan=%d; yalnız yedek kanal beklenir", fb.Load(), plain.Load())
	}
}
