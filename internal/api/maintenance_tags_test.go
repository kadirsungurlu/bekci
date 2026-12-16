package api

import (
	"fmt"
	"testing"
	"time"
)

// ÜRÜN-56: bakımı etiketle seçme; sonradan etiketlenen izleyici de girer.
func TestMaintenanceByTag(t *testing.T) {
	admin := setupAdmin(t)
	a := admin.push("A")
	b := admin.push("B")
	c := admin.push("C")
	var tag struct{ ID int64 }
	admin.mustDo("POST", "/api/tags", map[string]any{"name": "Veritabanı"}, &tag, 201)
	admin.mustDo("PUT", fmt.Sprintf("/api/monitors/%d/tags", a.ID), []map[string]any{{"tag_id": tag.ID}}, nil, 200)

	body := map[string]any{"title": "DB yaması", "strategy": "once", "start": localTime(-time.Hour), "end": localTime(time.Hour),
		"monitor_ids": []int64{}, "tag_ids": []int64{99999}}
	if code := admin.do("POST", "/api/maintenance", body, nil); code != 400 {
		t.Fatalf("bilinmeyen etiket: %d, 400 bekleniyordu", code)
	}
	body["tag_ids"] = []int64{tag.ID}
	body["monitor_ids"] = []int64{c.ID}
	var w maintenanceView
	admin.mustDo("POST", "/api/maintenance", body, &w, 201)
	if len(w.TagIDs) != 1 || w.TagIDs[0] != tag.ID || len(w.TagMonitorIDs) != 1 || w.TagMonitorIDs[0] != a.ID {
		t.Fatalf("pencere yanlış: tags=%v tag_monitors=%v", w.TagIDs, w.TagMonitorIDs)
	}
	inMaint := func() map[int64]bool {
		var list []monitorView
		admin.mustDo("GET", "/api/monitors", nil, &list, 200)
		out := map[int64]bool{}
		for _, m := range list {
			out[m.ID] = m.InMaintenance
		}
		return out
	}
	if got := inMaint(); !got[a.ID] || got[b.ID] || !got[c.ID] {
		t.Fatalf("in_maintenance yanlış: %v", got)
	}
	// Sonradan etiketlenen B hemen bakıma girer.
	admin.mustDo("PUT", fmt.Sprintf("/api/monitors/%d/tags", b.ID), []map[string]any{{"tag_id": tag.ID}}, nil, 200)
	if got := inMaint(); !got[b.ID] {
		t.Fatalf("sonradan etiketlenen bakımda değil: %v", got)
	}
	// Etiketten çıkarılan A bakımdan çıkar.
	admin.mustDo("PUT", fmt.Sprintf("/api/monitors/%d/tags", a.ID), []map[string]any{}, nil, 200)
	if got := inMaint(); got[a.ID] || !got[b.ID] {
		t.Fatalf("etiketi kaldırılan hâlâ bakımda: %v", got)
	}
	// Yalnız etiketle seçim geçerli; etiket silinince bağ da gider.
	var only maintenanceView
	admin.mustDo("POST", "/api/maintenance", map[string]any{"title": "Yalnız etiket", "strategy": "manual", "tag_ids": []int64{tag.ID}}, &only, 201)
	admin.mustDo("DELETE", fmt.Sprintf("/api/tags/%d", tag.ID), nil, nil, 200)
	var got maintenanceView
	admin.mustDo("GET", fmt.Sprintf("/api/maintenance/%d", w.ID), nil, &got, 200)
	if len(got.TagIDs) != 0 || len(got.TagMonitorIDs) != 0 {
		t.Fatalf("silinen etiket bakımda kaldı: %+v", got.TagIDs)
	}
	if m := inMaint(); m[b.ID] || !m[c.ID] {
		t.Fatalf("etiket silindikten sonra in_maintenance yanlış: %v", m)
	}
}
