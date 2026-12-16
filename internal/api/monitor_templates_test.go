package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestMonitorTemplates(t *testing.T) {
	pe := setupPages(t)
	editor, _ := pe.newUser("editor1", store.RoleEditor, nil)
	viewer, _ := pe.newUser("viewer1", store.RoleViewer, nil)
	const base = "/api/monitor-templates"

	viewer.mustDo("GET", base, nil, nil, 403)
	viewer.mustDo("POST", base, map[string]any{"name": "x"}, nil, 403)

	// Doğrulama: ad, tür biçimi, aralıklar, konum kuralı, bilinmeyen alan.
	editor.mustDo("POST", base, map[string]any{"name": " "}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": strings.Repeat("ş", 81)}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "settings": map[string]any{"type": "HTTP!"}}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "settings": map[string]any{"interval": -1}}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "settings": map[string]any{"locations": map[string]any{"down_when": "bazen"}}}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "settings": map[string]any{"url": "http://x"}}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "settings": map[string]any{"tags": []map[string]any{{"tag_id": 0}}}}, nil, 400)

	type view struct {
		ID       int64                   `json:"id"`
		Name     string                  `json:"name"`
		Settings monitorTemplateSettings `json:"settings"`
	}
	var a, b, c view
	editor.mustDo("POST", base, map[string]any{"name": " Web sitesi ", "settings": map[string]any{
		"type": "http", "interval": 60, "timeout": 10, "max_retries": 2,
		"notification_ids": []int64{3, 4},
		"tags":             []map[string]any{{"tag_id": 7, "value": " prod "}},
		"locations":        map[string]any{"include_local": true, "probe_ids": []int64{2}},
	}}, &a, 201)
	st := a.Settings
	if a.ID == 0 || a.Name != "Web sitesi" || st.Type != "http" || *st.Interval != 60 || *st.Timeout != 10 ||
		len(*st.NotificationIDs) != 2 || (*st.Tags)[0].Value != "prod" || st.Locations.DownWhen != "any" || st.ResendEvery != nil {
		t.Fatalf("şablon: %+v", a)
	}
	editor.mustDo("POST", base, map[string]any{"name": "boş"}, &b, 201)
	var list []view
	editor.mustDo("GET", base, nil, &list, 200)
	if len(list) != 2 || list[0].ID != b.ID || list[1].Settings.Type != "http" {
		t.Fatalf("liste: %+v", list)
	}

	editor.mustDo("PUT", fmt.Sprintf("%s/%d", base, a.ID), map[string]any{"name": "Web", "settings": map[string]any{"interval": 300}}, &c, 200)
	if c.Name != "Web" || *c.Settings.Interval != 300 || c.Settings.Type != "" || c.Settings.Tags != nil {
		t.Fatalf("güncelleme: %+v", c)
	}
	editor.mustDo("PUT", base+"/99999", map[string]any{"name": "x"}, nil, 404)
	viewer.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 403)
	editor.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 200)
	editor.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 404)
}
