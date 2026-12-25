package api

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// SAĞLAM-DEP6: bakım pencereleri yedekle yeni kuruluma taşınır; monitör ve
// etiket bağları yeni kimliklere çevrilir, ikinci yüklemede kopya eklenmez.
func TestBackupMaintenanceToNewInstall(t *testing.T) {
	a := setupAdmin(t)
	var site monitorView
	a.mustDo("POST", "/api/monitors", map[string]any{"name": "Site", "type": "tcp", "interval": 86400,
		"config": map[string]any{"host": "127.0.0.1", "port": 1}}, &site, 201)
	var tag tagView
	a.mustDo("POST", "/api/tags", map[string]any{"name": "Ortam", "color": "#2563eb"}, &tag, 201)
	a.mustDo("POST", "/api/maintenance", map[string]any{"title": "Gece yedeği", "strategy": "recurring_weekly",
		"timezone": "Europe/Istanbul", "weekdays": []int{0, 3}, "start_time": "02:00", "end_time": "03:30",
		"monitor_ids": []int64{site.ID}, "tag_ids": []int64{tag.ID}}, nil, 201)
	a.mustDo("POST", "/api/maintenance", map[string]any{"title": "Elle", "strategy": "manual", "active": false,
		"all_monitors": true}, nil, 201)

	doc, _ := a.exportDoc()
	if len(doc.Maintenance) != 2 {
		t.Fatalf("yedekte %d bakım penceresi, 2 bekleniyordu", len(doc.Maintenance))
	}

	// Boş kurulum: kimlikleri kaydırmak için önce başka bir monitör ve etiket.
	b := setupAdmin(t)
	b.mustDo("POST", "/api/monitors", map[string]any{"name": "Önceki", "type": "tcp", "interval": 86400,
		"config": map[string]any{"host": "127.0.0.1", "port": 2}}, nil, 201)
	b.mustDo("POST", "/api/tags", map[string]any{"name": "Önceki", "color": "#2563eb"}, nil, 201)
	sum := b.importDoc("/api/import", doc, 200)
	if sum.Created.Maintenance != 2 {
		t.Fatalf("eklenen bakım %d, 2 bekleniyordu: %+v", sum.Created.Maintenance, sum.Items)
	}
	var list []store.Maintenance
	b.mustDo("GET", "/api/maintenance", nil, &list, 200)
	var tags []tagView
	b.mustDo("GET", "/api/tags", nil, &tags, 200)
	tagID := map[string]int64{}
	for _, tg := range tags {
		tagID[tg.Name] = tg.ID
	}
	newSite := b.monitors()["Site"].ID
	got := map[string]store.Maintenance{}
	for _, m := range list {
		got[m.Title] = m
	}
	g := got["Gece yedeği"]
	if g.Strategy != "recurring_weekly" || g.StartTime != "02:00" || g.EndTime != "03:30" || len(g.Weekdays) != 2 ||
		len(g.MonitorIDs) != 1 || g.MonitorIDs[0] != newSite || len(g.TagIDs) != 1 || g.TagIDs[0] != tagID["Ortam"] || !g.Active {
		t.Fatalf("geri yüklenen pencere: %+v (site %d, etiket %d)", g, newSite, tagID["Ortam"])
	}
	if e := got["Elle"]; e.Active || !e.AllMonitors || e.Strategy != "manual" {
		t.Fatalf("elle pencere: %+v", e)
	}

	// Aynı dosya ikinci kez: kopya eklenmez.
	sum = b.importDoc("/api/import", doc, 200)
	if sum.Created.Maintenance != 0 || sum.Existing.Maintenance != 2 {
		t.Fatalf("ikinci yükleme: eklenen %d, var olan %d", sum.Created.Maintenance, sum.Existing.Maintenance)
	}
	// Değiştir modu bakım pencerelerini silmez ve çoğaltmaz.
	sum = b.importDoc("/api/import?mode=replace&confirm=yes", doc, 200)
	b.mustDo("GET", "/api/maintenance", nil, &list, 200)
	if len(list) != 2 || sum.Existing.Maintenance != 2 {
		t.Fatalf("değiştir sonrası %d pencere, var olan %d", len(list), sum.Existing.Maintenance)
	}
	for _, m := range list {
		if m.Title == "Gece yedeği" && (len(m.MonitorIDs) != 1 || len(m.TagIDs) != 1) {
			t.Fatalf("değiştir sonrası bağlar korunmadı: %+v", m)
		}
	}
}
