package probe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
)

// 446: outbox Main'e yüklenir; 5xx'te kayıt kalır, 2xx/404'te boşalır.
func TestFlushMeshOutbox(t *testing.T) {
	var status atomic.Int32
	status.Store(http.StatusInternalServerError)
	var got MeshOutboxBody
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/api/probe/mesh/outbox" || r.Method != http.MethodPost {
			http.NotFound(w, r)
			return
		}
		json.NewDecoder(r.Body).Decode(&got)
		w.WriteHeader(int(status.Load()))
	}))
	defer srv.Close()
	c, err := New(Config{Server: srv.URL, Token: "upr_x", AllowInsecure: true})
	if err != nil {
		t.Fatal(err)
	}
	ctx := context.Background()
	if err := c.FlushMeshOutbox(ctx); err != nil {
		t.Fatalf("boş kuyruk: %v", err)
	}
	for i := 0; i < MeshOutboxMax+5; i++ {
		c.QueueMeshOutbox(MeshOutboxItem{SentAt: int64(1000 + i), Channels: 1})
	}
	if n := c.MeshOutboxLen(); n != MeshOutboxMax {
		t.Fatalf("kuyruk sınırı: %d", n)
	}
	if err := c.FlushMeshOutbox(ctx); err == nil || c.MeshOutboxLen() != MeshOutboxMax {
		t.Fatalf("5xx'te kayıt kalmalı: %v %d", err, c.MeshOutboxLen())
	}
	status.Store(http.StatusNoContent)
	if err := c.FlushMeshOutbox(ctx); err != nil || c.MeshOutboxLen() != 0 {
		t.Fatalf("204 sonrası: %v %d", err, c.MeshOutboxLen())
	}
	if len(got.Items) != MeshOutboxMax || got.Items[0].SentAt != 1005 {
		t.Fatalf("gönderilen: %d kayıt, ilk %d", len(got.Items), got.Items[0].SentAt)
	}
	c.QueueMeshOutbox(MeshOutboxItem{SentAt: 1, Channels: 1})
	status.Store(http.StatusNotFound) // eski panel
	if err := c.FlushMeshOutbox(ctx); err != nil || c.MeshOutboxLen() != 0 {
		t.Fatalf("404 sonrası: %v %d", err, c.MeshOutboxLen())
	}
}
