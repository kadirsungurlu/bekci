package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestIncidentTemplates(t *testing.T) {
	pe := setupPages(t)
	editor, _ := pe.newUser("editor1", store.RoleEditor, nil)
	viewer, _ := pe.newUser("viewer1", store.RoleViewer, nil)
	const base = "/api/incident-templates"

	// İzleyici ne okur ne yazar.
	viewer.mustDo("GET", base, nil, nil, 403)
	viewer.mustDo("POST", base, map[string]any{"name": "x", "body": "y"}, nil, 403)

	// Doğrulama: ad gerekli, aşama geçerli, başlık ya da metin, uzunluklar.
	editor.mustDo("POST", base, map[string]any{"name": " ", "body": "y"}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "state": "bozuk", "body": "y"}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a"}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": strings.Repeat("ş", 81), "body": "y"}, nil, 400)
	editor.mustDo("POST", base, map[string]any{"name": "a", "title": strings.Repeat("b", 201)}, nil, 400)

	var a, b store.IncidentTemplate
	editor.mustDo("POST", base, map[string]any{"name": "  Planlı bakım ", "title": "Planlı bakım", "state": "monitoring", "body": " Bakım sürüyor. "}, &a, 201)
	if a.ID == 0 || a.Name != "Planlı bakım" || a.State != "monitoring" || a.Body != "Bakım sürüyor." {
		t.Fatalf("şablon: %+v", a)
	}
	// Aşama boşsa investigating; başlıksız şablon (güncelleme formu) olur.
	editor.mustDo("POST", base, map[string]any{"name": "araştırıyoruz", "body": "İnceliyoruz."}, &b, 201)
	if b.State != store.StateInvestigating || b.Title != "" {
		t.Fatalf("varsayılan: %+v", b)
	}
	var list []store.IncidentTemplate
	editor.mustDo("GET", base, nil, &list, 200)
	if len(list) != 2 || list[0].ID != b.ID {
		t.Fatalf("liste ada göre sıralı değil: %+v", list)
	}

	editor.mustDo("PUT", fmt.Sprintf("%s/%d", base, a.ID), map[string]any{"name": "Bakım", "body": "Bitti.", "state": "resolved"}, &a, 200)
	if a.Name != "Bakım" || a.State != "resolved" || a.Title != "" {
		t.Fatalf("güncelleme: %+v", a)
	}
	editor.mustDo("PUT", base+"/99999", map[string]any{"name": "x", "body": "y"}, nil, 404)
	viewer.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 403)
	editor.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 200)
	editor.mustDo("DELETE", fmt.Sprintf("%s/%d", base, a.ID), nil, nil, 404)
	editor.mustDo("GET", base, nil, &list, 200)
	if len(list) != 1 {
		t.Fatalf("silme sonrası: %+v", list)
	}
}
