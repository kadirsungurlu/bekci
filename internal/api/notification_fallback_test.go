package api

import (
	"context"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Yedek kanal işareti (Mesh-2 444): oluşturmada varsayılan kapalı, PUT'ta
// alan yoksa korunur, açılıp kapanması işlem kaydına yazılır; store yalnız
// etkin yedek kanalları döndürür.
func TestNotificationFallback(t *testing.T) {
	e, srv := setupAdminSrv(t)
	ctx := context.Background()
	hook := map[string]any{"url": "https://example.com/hook"}

	var plain, fb store.Notification
	e.mustDo("POST", "/api/notifications", map[string]any{"name": "Düz", "type": "webhook", "config": hook}, &plain, 201)
	if plain.Fallback {
		t.Fatal("alan yokken yedek kanal kapalı olmalı")
	}
	e.mustDo("POST", "/api/notifications", map[string]any{"name": "Yedek", "type": "webhook", "config": hook, "fallback": true}, &fb, 201)
	if !fb.Fallback {
		t.Fatal("fallback: true kaydedilmedi")
	}
	// Eski istemci: alan yok -> korunur.
	e.mustDo("PUT", "/api/notifications/"+itoa(fb.ID), map[string]any{"name": "Yedek 2", "type": "webhook", "config": hook}, &fb, 200)
	if !fb.Fallback || fb.Name != "Yedek 2" {
		t.Fatalf("alan yokken işaret korunmalı: %+v", fb)
	}
	// Düz kanalı aç, sonra kapat.
	e.mustDo("PUT", "/api/notifications/"+itoa(plain.ID), map[string]any{"name": "Düz", "type": "webhook", "config": hook, "fallback": true}, &plain, 200)
	if !plain.Fallback {
		t.Fatal("PUT fallback: true uygulanmadı")
	}
	list, err := srv.store.FallbackNotifications(ctx)
	if err != nil || len(list) != 2 {
		t.Fatalf("iki yedek kanal bekleniyordu: %d %v", len(list), err)
	}
	e.mustDo("PUT", "/api/notifications/"+itoa(plain.ID), map[string]any{"name": "Düz", "type": "webhook", "config": hook, "fallback": false}, &plain, 200)
	// Etkin olmayan yedek kanal listeye girmez.
	e.mustDo("PUT", "/api/notifications/"+itoa(fb.ID), map[string]any{"name": "Yedek 2", "type": "webhook", "config": hook, "active": false}, &fb, 200)
	if !fb.Fallback {
		t.Fatal("devre dışı bırakmak işareti silmemeli")
	}
	if list, _ = srv.store.FallbackNotifications(ctx); len(list) != 0 {
		t.Fatalf("yedek kanal kalmamalıydı: %+v", list)
	}
	var got []store.Notification
	e.mustDo("GET", "/api/notifications", nil, &got, 200)
	for _, n := range got {
		if n.ID == fb.ID && !n.Fallback {
			t.Fatal("liste yedek işaretini döndürmüyor")
		}
	}
	audit, err := srv.store.ListAudit(ctx, 0, 50)
	if err != nil {
		t.Fatal(err)
	}
	var on, off bool
	for _, a := range audit {
		if a.Action != "notification.update" && a.Action != "notification.create" {
			continue
		}
		on = on || strings.Contains(a.Detail, "yedek kanal açıldı")
		off = off || strings.Contains(a.Detail, "yedek kanal kapatıldı")
	}
	if !on || !off {
		t.Fatalf("işlem kaydında yedek kanal değişimi yok (açıldı=%v kapatıldı=%v)", on, off)
	}
}
