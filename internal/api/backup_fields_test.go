package api

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// checkFields full'ün her alanı plain'den farklı mı (yeni alan eklenince burası
// düşer: aşağıdaki örneğe ve yedeğe ekleyin) ve got'ta aynen duruyor mu.
func checkFields(t *testing.T, kind string, plain, full, got any, skip ...string) {
	t.Helper()
	ignore := map[string]bool{}
	for _, s := range skip {
		ignore[s] = true
	}
	p, f, g := reflect.ValueOf(plain), reflect.ValueOf(full), reflect.ValueOf(got)
	for i := range f.NumField() {
		name := f.Type().Field(i).Name
		if ignore[name] {
			continue
		}
		pj, _ := json.Marshal(p.Field(i).Interface())
		fj, _ := json.Marshal(f.Field(i).Interface())
		gj, _ := json.Marshal(g.Field(i).Interface())
		if string(pj) == string(fj) {
			t.Errorf("%s.%s örnekte varsayılan değerde (%s): farklı bir değer verin", kind, name, fj)
		}
		if string(gj) != string(fj) {
			t.Errorf("%s.%s geri yüklemede kayboldu: %s, %s bekleniyordu", kind, name, gj, fj)
		}
	}
}

func TestRestoreKeepsChannelAndPageSettings(t *testing.T) {
	a, srv := setupAdminSrv(t)
	ctx := context.Background()
	cfg := map[string]any{"url": "http://127.0.0.1:9/kanca"}
	a.mustDo("POST", "/api/notifications", map[string]any{"name": "sade", "type": "webhook", "config": map[string]any{"url": "http://127.0.0.1:9/sade"}}, nil, 201)
	a.mustDo("POST", "/api/notifications", map[string]any{"name": "dolu", "type": "webhook", "config": cfg,
		"is_default": true, "active": false, "events": []string{"down"}, "delay_min": 3, "escalate_min": 20, "lang": "en",
		"quiet_hours": map[string]any{"start": "22:00", "end": "07:00"},
		"fallback":    true, "group_sec": 90, "rate_per_hour": 12}, nil, 201)
	a.mustDo("POST", "/api/status-pages", map[string]any{"slug": "sade", "title": "Sade", "published": false, "sections": []any{}}, nil, 201)
	a.mustDo("POST", "/api/status-pages", map[string]any{"slug": "dolu", "title": "Dolu", "sections": []any{},
		"description": "Açıklama", "footer": "Alt", "custom_domain": "durum.example.com", "show_targets": true, "published": true,
		"bar_range": "90d", "show_incidents": false, "collapsible": true, "lang": "en", "password": "sayfa-sifresi-1",
		"layout": map[string]any{"style": "grid"}, "incident_days": 30, "uptime_windows": []string{"7d", "30d"},
		"maint_remind_hours": 0, "show_latency": true, "members_only": true, "noindex": true, "custom_css": ".x{color:red}",
		"analytics": map[string]any{"provider": "ga4", "site": "G-ABC1234567"}, "translations": map[string]any{"tr": map[string]any{"title": "Dolu TR"}}}, nil, 201)
	channels := func() map[string]store.Notification {
		list, err := srv.store.ListNotifications(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.Notification{}
		for _, n := range list {
			out[n.Name] = n
		}
		return out
	}
	pages := func() map[string]store.StatusPage {
		list, err := srv.store.ListPages(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.StatusPage{}
		for _, p := range list {
			out[p.Slug] = p
		}
		return out
	}
	// Abonelik ucu sistem e-postası ister; burada yalnız taşınması sınanıyor.
	sub := pages()["dolu"]
	sub.Subscriptions = true
	if err := srv.store.UpdatePage(ctx, &sub); err != nil {
		t.Fatal(err)
	}
	wantN, wantP := channels(), pages()
	_, raw := a.exportDoc()
	a.importDoc("/api/import?mode=replace&confirm=yes", json.RawMessage(raw), 200)
	gotN, gotP := channels(), pages()
	checkFields(t, "kanal", wantN["sade"], wantN["dolu"], gotN["dolu"], "ID", "Type", "CreatedAt", "UpdatedAt", "TagRules", "BindLevel")
	checkFields(t, "sayfa", wantP["sade"], wantP["dolu"], gotP["dolu"], "ID", "Sections", "HasLogo", "CreatedAt", "UpdatedAt")
	if h := gotP["sade"].MaintRemindHours; h != 24 {
		t.Errorf("sade sayfanın hatırlatması %d", h)
	}

	// Bu alanları bilmeyen eski dosya: gizli sayfa herkese açılmaz, hatırlatma
	// varsayılanda kalır; sınır dışı değer kaydı düşürmez.
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	for _, p := range doc["status_pages"].([]any) {
		m := p.(map[string]any)
		delete(m, "members_only")
		delete(m, "maint_remind_hours")
	}
	for _, n := range doc["notifications"].([]any) {
		m := n.(map[string]any)
		m["group_sec"], m["rate_per_hour"] = 99999, -5
	}
	a.importDoc("/api/import?mode=replace&confirm=yes", doc, 200)
	gotN, gotP = channels(), pages()
	if p := gotP["dolu"]; !p.MembersOnly || p.MaintRemindHours != 24 {
		t.Errorf("eski dosya: üyelere özel=%v hatırlatma=%d", p.MembersOnly, p.MaintRemindHours)
	}
	if gotP["sade"].MembersOnly {
		t.Error("açık sayfa üyelere özel oldu")
	}
	if n, ok := gotN["dolu"]; !ok || n.GroupSec != maxNotifyGroupSec || n.RatePerHour != 0 {
		t.Errorf("sınır dışı değer: %v %+v", ok, n)
	}
}
