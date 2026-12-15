package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestIncidentNotesAndPostmortem(t *testing.T) {
	pe := setupPages(t)
	a := pe.seedMonitor("A", "https://a.example.com")
	now := pe.s.now().Unix()
	pe.beat(a.ID, now, store.StatusUp)
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "acme", "title": "Acme",
		"sections": []map[string]any{{"title": "Web", "monitors": []map[string]any{{"id": a.ID, "name": "Site"}}}}}, &p, 201)
	editor, _ := pe.newUser("editor1", store.RoleEditor, nil)
	editor2, _ := pe.newUser("editor2", store.RoleEditor, nil)
	viewer, _ := pe.newUser("viewer1", store.RoleViewer, nil)

	var inc store.Incident
	editor.mustDo("POST", "/api/incidents", map[string]any{"page_id": p.ID, "title": "Veritabanı yavaş", "severity": "major",
		"monitor_ids": []int64{a.ID}, "body": "İnceliyoruz."}, &inc, 201)
	base := fmt.Sprintf("/api/incidents/%d", inc.ID)

	// İç notlar: izleyici ne okur ne yazar; editör yazar, boş/uzun red.
	viewer.mustDo("GET", base+"/notes", nil, nil, 403)
	viewer.mustDo("POST", base+"/notes", map[string]any{"body": "x"}, nil, 403)
	editor.mustDo("POST", base+"/notes", map[string]any{"body": "  "}, nil, 400)
	editor.mustDo("POST", "/api/incidents/99999/notes", map[string]any{"body": "x"}, nil, 404)
	var n store.IncidentNote
	editor.mustDo("POST", base+"/notes", map[string]any{"body": "GIZLI-NOT disk değişecek"}, &n, 201)
	if n.ID == 0 || n.Username != "editor1" {
		t.Fatalf("not: %+v", n)
	}
	var notes []store.IncidentNote
	editor2.mustDo("GET", base+"/notes", nil, &notes, 200)
	if len(notes) != 1 || notes[0].Body != "GIZLI-NOT disk değişecek" {
		t.Fatalf("notlar: %+v", notes)
	}
	// Başkasının notunu editör silemez, yönetici siler.
	editor2.mustDo("DELETE", fmt.Sprintf("%s/notes/%d", base, n.ID), nil, nil, 403)

	// Olay sonrası: taslak izleyiciye görünmez, genel sayfada yok.
	viewer.mustDo("PUT", base+"/postmortem", map[string]any{"body": "x"}, nil, 403)
	var pm store.Postmortem
	editor.mustDo("PUT", base+"/postmortem", map[string]any{"body": "## Kök neden\nDisk doldu.", "published": false}, &pm, 200)
	if pm.Body == "" || pm.Published || pm.UpdatedBy != "editor1" {
		t.Fatalf("taslak: %+v", pm)
	}
	pm = store.Postmortem{}
	viewer.mustDo("GET", base+"/postmortem", nil, &pm, 200)
	if pm.Body != "" {
		t.Fatalf("izleyici taslağı görmemeli: %+v", pm)
	}
	pub := func() map[string]any {
		var out map[string]any
		pe.anon().mustDo("GET", "/api/public/pages/acme", nil, &out, 200)
		return out
	}
	body := fmt.Sprint(pub())
	if strings.Contains(body, "Kök neden") || strings.Contains(body, "GIZLI-NOT") {
		t.Fatalf("taslak ya da not genel sayfada: %s", body)
	}
	// Yayın: genel sayfada olayın altında görünür, iç not yine yok.
	editor.mustDo("PUT", base+"/postmortem", map[string]any{"body": "## Kök neden\nDisk doldu.", "published": true}, &pm, 200)
	body = fmt.Sprint(pub())
	if !strings.Contains(body, "Kök neden") || strings.Contains(body, "GIZLI-NOT") {
		t.Fatalf("yayınlanmış metin genel sayfada olmalı, not olmamalı: %s", body)
	}
	pm = store.Postmortem{}
	viewer.mustDo("GET", base+"/postmortem", nil, &pm, 200)
	if !pm.Published || pm.UpdatedBy != "" {
		t.Fatalf("izleyici yayını görür, yazanı görmez: %+v", pm)
	}
	// Boş metin kaydı siler.
	pm = store.Postmortem{}
	editor.mustDo("PUT", base+"/postmortem", map[string]any{"body": "", "published": true}, &pm, 200)
	if pm.Body != "" || pm.Published {
		t.Fatalf("silinmeli: %+v", pm)
	}
	if strings.Contains(fmt.Sprint(pub()), "Kök neden") {
		t.Fatal("silinen metin genel sayfada")
	}
	// Olay silinince notlar da gider.
	pe.mustDo("DELETE", fmt.Sprintf("%s/notes/%d", base, n.ID), nil, nil, 200)
	pe.mustDo("DELETE", fmt.Sprintf("%s/notes/%d", base, n.ID), nil, nil, 404)
}
