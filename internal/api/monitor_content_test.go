package api

import (
	"context"
	"strconv"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-26b: içerik izleme açık http monitörünün ayrıntısında son değişiklik.
func TestMonitorDetailContent(t *testing.T) {
	e, srv := setupAdminSrv(t)
	var on, off monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Site", "type": "http", "interval": 86400,
		"config": map[string]any{"url": "http://127.0.0.1:1/", "content_change": true}}, &on, 201)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Kapalı", "type": "http", "interval": 86400,
		"config": map[string]any{"url": "http://127.0.0.1:1/"}}, &off, 201)
	ctx := context.Background()
	for _, id := range []int64{on.ID, off.ID} {
		if err := srv.store.SaveMonitorContent(ctx, id, store.MonitorContent{Hash: "h", Excerpt: "yeni", PrevExcerpt: "eski", Mode: "body", ChangedAt: 1700000000}, 1700000000); err != nil {
			t.Fatal(err)
		}
	}
	var got struct {
		Content *struct {
			Ex        string `json:"excerpt"`
			Prev      string `json:"prev_excerpt"`
			ChangedAt int64  `json:"changed_at"`
		} `json:"content"`
	}
	e.mustDo("GET", "/api/monitors/"+strconv.FormatInt(on.ID, 10), nil, &got, 200)
	if got.Content == nil || got.Content.Ex != "yeni" || got.Content.Prev != "eski" || got.Content.ChangedAt != 1700000000 {
		t.Fatalf("içerik alanı: %+v", got.Content)
	}
	got.Content = nil
	e.mustDo("GET", "/api/monitors/"+strconv.FormatInt(off.ID, 10), nil, &got, 200)
	if got.Content != nil {
		t.Fatalf("içerik izleme kapalıyken alan gelmemeli: %+v", got.Content)
	}
}
