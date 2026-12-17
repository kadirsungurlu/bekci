package api

import (
	"encoding/json"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestListViews(t *testing.T) {
	admin, srv := setupAdminSrv(t)
	type resp struct {
		Views []store.ListView `json:"views"`
	}
	var r resp
	admin.mustDo("GET", "/api/auth/list-views", nil, &r, 200)
	if r.Views == nil || len(r.Views) != 0 {
		t.Fatalf("boş liste bekleniyordu: %+v", r.Views)
	}
	views := []map[string]any{
		{"name": "  Çalışmayan üretim ", "filter": "down", "sort": "name", "tag": "3", "search": " api "},
		{"name": "Tümü", "filter": "all", "sort": "status", "tag": "", "search": ""},
	}
	admin.mustDo("PUT", "/api/auth/list-views", map[string]any{"views": views}, &r, 200)
	if len(r.Views) != 2 || r.Views[0].Name != "Çalışmayan üretim" || r.Views[0].Search != "api" {
		t.Fatalf("kayıt: %+v", r.Views)
	}
	// Kullanıcı başına: başka kullanıcı görmez.
	viewer, vu := admin.newUser("izleyen", store.RoleViewer, nil)
	viewer.mustDo("GET", "/api/auth/list-views", nil, &r, 200)
	if len(r.Views) != 0 {
		t.Fatalf("başka kullanıcının görünümü sızdı: %+v", r.Views)
	}
	viewer.mustDo("PUT", "/api/auth/list-views", map[string]any{"views": views[:1]}, nil, 200)
	admin.mustDo("GET", "/api/auth/list-views", nil, &r, 200)
	if len(r.Views) != 2 {
		t.Fatalf("yönetici listesi değişti: %+v", r.Views)
	}

	bad := []map[string]any{
		{"name": "", "filter": "all", "sort": "status"},
		{"name": strings.Repeat("a", 61), "filter": "all", "sort": "status"},
		{"name": "x", "filter": "hepsi", "sort": "status"},
		{"name": "x", "filter": "all", "sort": "boyut"},
		{"name": "x", "filter": "all", "sort": "status", "tag": "1;2"},
	}
	for _, b := range bad {
		var raw json.RawMessage
		if code := admin.do("PUT", "/api/auth/list-views", map[string]any{"views": []any{b}}, &raw); code != 400 {
			t.Errorf("%v: %d %s", b, code, raw)
		}
	}
	var raw json.RawMessage
	dup := []any{views[1], map[string]any{"name": "TÜMÜ", "filter": "up", "sort": "status"}}
	if code := admin.do("PUT", "/api/auth/list-views", map[string]any{"views": dup}, &raw); code != 400 {
		t.Errorf("aynı ad: %d %s", code, raw)
	}
	many := make([]any, 21)
	for i := range many {
		many[i] = map[string]any{"name": strings.Repeat("v", i+1), "filter": "all", "sort": "status"}
	}
	if code := admin.do("PUT", "/api/auth/list-views", map[string]any{"views": many}, &raw); code != 400 {
		t.Errorf("21 görünüm: %d", code)
	}

	// Kullanıcı silinince kaydı da gider.
	if err := srv.store.DeleteUser(t.Context(), vu.ID); err != nil {
		t.Fatal(err)
	}
	if _, ok, _ := srv.store.GetSetting(t.Context(), "list_views:"+itoa(vu.ID)); ok {
		t.Error("silinen kullanıcının görünümleri kaldı")
	}
}
