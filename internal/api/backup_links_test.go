package api

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Değiştir kipi sayfa, monitör ve etiketi silip yeniden kurar; yedek dosyasında
// yer almayan bağlı kayıtlar (webhook aboneleri, gelen uyarı belirteci,
// etiketli bakım kapsamı, elle açılan olayın izleyicileri, SLA hedefi) yeni
// kayıtlara taşınmalı.
func TestReplaceKeepsDependentRows(t *testing.T) {
	a, srv := setupAdminSrv(t)
	ctx := context.Background()
	st := srv.store
	id := func(m map[string]any) int64 { return int64(m["id"].(float64)) }

	// SQLite silinen en büyük kimliği yeniden kullanır: baştaki geçici kayıtlar
	// eski ve yeni kimliklerin farklı olmasını sağlar.
	var tmpTag, tmpPage, tmpMon map[string]any
	a.mustDo("POST", "/api/tags", map[string]any{"name": "Geçici", "color": "#2563eb"}, &tmpTag, 201)
	a.mustDo("POST", "/api/status-pages", map[string]any{"slug": "gecici", "title": "Geçici"}, &tmpPage, 201)
	a.mustDo("POST", "/api/monitors", map[string]any{"name": "Geçici", "type": "push", "interval": 86400, "config": map[string]any{}}, &tmpMon, 201)

	var tag, page, mon1, mon2, other, inc map[string]any
	a.mustDo("POST", "/api/tags", map[string]any{"name": "Müşteri", "color": "#2563eb"}, &tag, 201)
	a.mustDo("POST", "/api/status-pages", map[string]any{"slug": "durum", "title": "Durum"}, &page, 201)
	in := map[string]any{"name": "Uyarı", "type": "incoming", "interval": 60, "config": map[string]any{}}
	// Aynı adlı iki izleyici ve aynı adla başka tür: belirteç doğru olana gitmeli.
	a.mustDo("POST", "/api/monitors", map[string]any{"name": "Uyarı", "type": "push", "interval": 86400, "config": map[string]any{}}, &other, 201)
	a.mustDo("POST", "/api/monitors", in, &mon1, 201)
	a.mustDo("POST", "/api/monitors", in, &mon2, 201)
	now := srv.now().Unix()
	tok, err := st.RotateIncomingToken(ctx, id(mon2), now)
	if err != nil {
		t.Fatal(err)
	}
	a.mustDo("PUT", fmt.Sprintf("/api/monitors/%d/sla", id(mon2)), map[string]any{"target": 99.5, "window_days": 90}, nil, 200)
	hook := store.PageWebhook{PageID: id(page), Kind: "webhook", URL: "https://ornek.example/k", Secret: "imza-sirri", CreatedAt: now}
	if err := st.CreatePageWebhook(ctx, &hook); err != nil {
		t.Fatal(err)
	}
	var maint maintenanceView
	a.mustDo("POST", "/api/maintenance", map[string]any{"title": "Bakım", "strategy": "manual", "timezone": "Europe/Istanbul",
		"monitor_ids": []int64{}, "tag_ids": []int64{id(tag)}}, &maint, 201)
	a.mustDo("POST", "/api/incidents", map[string]any{"title": "Kesinti", "severity": "major", "page_id": id(page),
		"monitor_ids": []int64{id(mon2)}, "body": "İnceliyoruz"}, &inc, 201)

	a.mustDo("DELETE", fmt.Sprintf("/api/tags/%d", id(tmpTag)), nil, nil, 200)
	a.mustDo("DELETE", fmt.Sprintf("/api/status-pages/%d", id(tmpPage)), nil, nil, 200)
	a.mustDo("DELETE", fmt.Sprintf("/api/monitors/%d", id(tmpMon)), nil, nil, 200)

	_, raw := a.exportDoc()
	a.importDoc("/api/import?mode=replace&confirm=yes", json.RawMessage(raw), 200)

	list, err := st.ListMonitors(ctx)
	if err != nil {
		t.Fatal(err)
	}
	var newIncoming []int64
	for _, m := range list {
		if m.Type == "incoming" {
			newIncoming = append(newIncoming, m.ID)
		}
	}
	if len(newIncoming) != 2 || newIncoming[1] == id(mon2) {
		t.Fatalf("monitörler yeniden oluşturulmadı: %v", newIncoming)
	}
	want := newIncoming[1]
	if got, err := st.ResolveIncomingToken(ctx, tok, now); err != nil || got != want {
		t.Errorf("gelen uyarı belirteci: monitör %d (%v), %d bekleniyordu", got, err, want)
	}
	if v, err := st.MonitorSLA(ctx, want); err != nil || v == nil || v.Target != 99.5 || v.WindowDays != 90 {
		t.Errorf("SLA hedefi: %+v %v", v, err)
	}
	pages, err := st.ListPages(ctx)
	if err != nil || len(pages) != 1 {
		t.Fatalf("sayfalar: %d %v", len(pages), err)
	}
	hooks, err := st.ListPageWebhooks(ctx, pages[0].ID)
	if err != nil || len(hooks) != 1 || hooks[0].URL != hook.URL || hooks[0].Secret != hook.Secret || hooks[0].Kind != "webhook" {
		t.Errorf("webhook aboneleri: %+v %v", hooks, err)
	}
	tags, err := st.ListTags(ctx)
	if err != nil || len(tags) != 1 {
		t.Fatalf("etiketler: %+v %v", tags, err)
	}
	var mv maintenanceView
	a.mustDo("GET", fmt.Sprintf("/api/maintenance/%d", maint.ID), nil, &mv, 200)
	if len(mv.TagIDs) != 1 || mv.TagIDs[0] != tags[0].ID {
		t.Errorf("bakım etiketleri: %v, [%d] bekleniyordu", mv.TagIDs, tags[0].ID)
	}
	var iv struct {
		Affected []struct {
			ID int64 `json:"id"`
		} `json:"affected"`
	}
	var rawInc json.RawMessage
	a.mustDo("GET", fmt.Sprintf("/api/incidents/%d", id(inc)), nil, &rawInc, 200)
	if json.Unmarshal(rawInc, &iv); len(iv.Affected) != 1 || iv.Affected[0].ID != want {
		t.Errorf("olayın izleyicileri: %s", rawInc)
	}
}

// SLA hedefi dosyada taşınır: boş kuruluma geri yüklemede de gelir, sınır dışı
// değer izleyiciyi düşürmeden atılır.
func TestBackupCarriesSLA(t *testing.T) {
	a, srv := setupAdminSrv(t)
	ctx := context.Background()
	m := a.httpMonitor("Site", "http://127.0.0.1:9/a")
	a.httpMonitor("Bozuk", "http://127.0.0.1:9/b")
	a.mustDo("PUT", fmt.Sprintf("/api/monitors/%d/sla", m.ID), map[string]any{"target": 99.9, "window_days": 7}, nil, 200)
	_, raw := a.exportDoc()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, x := range doc["monitors"].([]any) {
		if mm := x.(map[string]any); mm["name"] == "Bozuk" {
			mm["sla"] = map[string]any{"target": 250, "window_days": 5}
		}
	}
	for _, x := range a.monitors() {
		a.mustDo("DELETE", fmt.Sprintf("/api/monitors/%d", x.ID), nil, nil, 200)
	}
	a.importDoc("/api/import", doc, 200)
	after := a.monitors()
	if len(after) != 2 {
		t.Fatalf("monitörler: %d", len(after))
	}
	if v, err := srv.store.MonitorSLA(ctx, after["Site"].ID); err != nil || v == nil || v.Target != 99.9 || v.WindowDays != 7 {
		t.Errorf("SLA hedefi: %+v %v", v, err)
	}
	if v, err := srv.store.MonitorSLA(ctx, after["Bozuk"].ID); err != nil || v != nil {
		t.Errorf("sınır dışı SLA alındı: %+v %v", v, err)
	}
}
