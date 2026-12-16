package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestStatusPageTranslations(t *testing.T) {
	pe := setupPages(t)
	m := pe.seedMonitor("A", "https://a.example.com")
	body := func(tr any) map[string]any {
		b := map[string]any{"slug": "genel", "title": "Durum", "lang": "tr", "description": "Hizmetler",
			"sections": []map[string]any{{"monitors": []map[string]any{{"id": m.ID}}}}}
		if tr != nil {
			b["translations"] = tr
		}
		return b
	}
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", body(nil), &p, 201)
	url := fmt.Sprintf("/api/status-pages/%d", p.ID)

	pe.mustDo("PUT", url, body(map[string]any{"de": map[string]any{"title": "Status"}}), nil, 400)
	pe.mustDo("PUT", url, body(map[string]any{"en": map[string]any{"title": strings.Repeat("x", 101)}}), nil, 400)
	// Sayfanın kendi dili atılır, boşluklar kırpılır.
	pe.mustDo("PUT", url, body(map[string]any{
		"en": map[string]any{"title": " Status ", "description": "Services", "footer": ""},
		"tr": map[string]any{"title": "yok sayılır"},
	}), nil, 200)
	// Alan gönderilmezse değişmez.
	pe.mustDo("PUT", url, body(nil), nil, 200)

	var pub struct {
		Title        string                    `json:"title"`
		Translations map[string]store.PageText `json:"translations"`
	}
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if pub.Title != "Durum" || len(pub.Translations) != 1 || pub.Translations["en"] != (store.PageText{Title: "Status", Description: "Services"}) {
		t.Fatalf("genel yanıtta çeviri yanlış: %+v", pub)
	}
	// Sayfa dili en olunca en çevirisi gizlenir.
	b := body(nil)
	b["lang"] = "en"
	pe.mustDo("PUT", url, b, nil, 200)
	pub.Translations = nil
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if pub.Translations != nil {
		t.Fatalf("kendi dilinin çevirisi görünmemeli: %+v", pub.Translations)
	}
	// {} hepsini kaldırır.
	pe.mustDo("PUT", url, body(map[string]any{}), nil, 200)
	var got struct {
		Translations map[string]store.PageText `json:"translations"`
	}
	pe.mustDo("GET", url, nil, &got, 200)
	if len(got.Translations) != 0 {
		t.Fatalf("kaldırılmalıydı: %+v", got.Translations)
	}
}
