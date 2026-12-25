package api

import (
	"context"
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/backup"
)

// SAĞLAM-DEP6b: durum sayfası webhook / Slack aboneleri yedekle yeni kuruluma
// sırlarıyla taşınır; ikinci yükleme ve değiştir modu aynı adresi çoğaltmaz.
func TestBackupPageWebhooksToNewInstall(t *testing.T) {
	a := setupAdmin(t)
	var page struct {
		ID int64 `json:"id"`
	}
	a.mustDo("POST", "/api/status-pages", map[string]any{"slug": "genel", "title": "Genel", "sections": []any{}}, &page, 201)
	base := fmt.Sprintf("/api/status-pages/%d/webhooks", page.ID)
	var hook struct {
		Secret string `json:"secret"`
	}
	a.mustDo("POST", base, map[string]string{"kind": "webhook", "url": "https://ornek.com/kanca"}, &hook, 201)
	a.mustDo("POST", base, map[string]string{"kind": "slack", "url": "https://hooks.slack.com/services/T/B/x"}, nil, 201)

	doc, _ := a.exportDoc()
	if len(doc.StatusPages) != 1 || len(doc.StatusPages[0].Webhooks) != 2 {
		t.Fatalf("yedekte webhook yok: %+v", doc.StatusPages)
	}
	// Bozuk kayıtlar atlanır, sayfa yine gelir.
	doc.StatusPages[0].Webhooks = append(doc.StatusPages[0].Webhooks,
		doc.StatusPages[0].Webhooks[0])
	doc.StatusPages[0].Webhooks = append(doc.StatusPages[0].Webhooks,
		backup.PageWebhook{Kind: "slack", URL: "https://ornek.com/"}, backup.PageWebhook{Kind: "sms", URL: "https://ornek.com/sms"})

	b, bs := setupAdminSrv(t)
	b.mustDo("POST", "/api/status-pages", map[string]any{"slug": "onceki", "title": "Önceki", "sections": []any{}}, nil, 201)
	sum := b.importDoc("/api/import", doc, 200)
	if sum.Created.StatusPages != 1 {
		t.Fatalf("sayfa eklenmedi: %+v", sum.Items)
	}
	check := func(when string) {
		t.Helper()
		pages, err := bs.store.ListPages(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var id int64
		for _, p := range pages {
			if p.Slug == "genel" {
				id = p.ID
			}
		}
		hs, err := bs.store.ListPageWebhooks(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		if len(hs) != 2 {
			t.Fatalf("%s: %d webhook, 2 bekleniyordu: %+v", when, len(hs), hs)
		}
		for _, h := range hs {
			if h.Kind == "webhook" && (h.URL != "https://ornek.com/kanca" || h.Secret != hook.Secret) {
				t.Fatalf("%s: webhook sırrı ya da adresi taşınmadı: %+v", when, h)
			}
			if h.Kind == "slack" && h.URL != "https://hooks.slack.com/services/T/B/x" {
				t.Fatalf("%s: slack adresi: %+v", when, h)
			}
		}
	}
	check("ilk yükleme")
	if sum = b.importDoc("/api/import", doc, 200); len(sum.Items) == 0 {
		t.Fatal("özet boş")
	}
	check("ikinci yükleme")
	b.importDoc("/api/import?mode=replace&confirm=yes", doc, 200)
	check("değiştir")
}
