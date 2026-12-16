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

// Yedekte diğer dil metinleri, özel CSS, gecikme grafiği ve analitik taşınır;
// geçersiz alan atılır, sayfa yine eklenir (ÜRÜN-49b).
func TestStatusPageExtrasBackup(t *testing.T) {
	src := setupPages(t)
	m := src.seedMonitor("A", "https://a.example.com")
	src.mustDo("POST", "/api/status-pages", map[string]any{"slug": "genel", "title": "Durum", "lang": "tr",
		"sections":   []map[string]any{{"title": "Web", "titles": map[string]any{"en": " Web EN ", "tr": "atılır"}, "monitors": []map[string]any{{"id": m.ID}}}},
		"custom_css": ".x{color:red}", "show_latency": true,
		"analytics":    map[string]any{"provider": "plausible", "site": "durum.example.com"},
		"translations": map[string]any{"en": map[string]any{"title": "Status", "footer": "Foot"}}}, nil, 201)
	src.mustDo("POST", "/api/status-pages", map[string]any{"slug": "kotu", "title": "K",
		"sections": []map[string]any{{"titles": map[string]any{"de": "x"}}}}, nil, 400)
	var pub struct {
		Sections []struct {
			Titles map[string]string `json:"titles"`
		} `json:"sections"`
	}
	src.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if len(pub.Sections) != 1 || len(pub.Sections[0].Titles) != 1 || pub.Sections[0].Titles["en"] != "Web EN" {
		t.Fatalf("genel yanıtta grup adı çevirisi: %+v", pub)
	}
	doc, _ := src.env.exportDoc()
	bp := doc.StatusPages[0]
	if bp.Sections[0].Titles["en"] != "Web EN" || len(bp.Sections[0].Titles) != 1 {
		t.Fatalf("yedekte grup adı çevirisi: %+v", bp.Sections)
	}
	if bp.CustomCSS == "" || !bp.ShowLatency || bp.Analytics == nil || bp.Translations["en"].Title != "Status" {
		t.Fatalf("yedekte alanlar yok: %+v", bp)
	}

	dst := setupPages(t)
	dst.env.importDoc("/api/import?mode=replace&confirm=yes", doc, 200)
	var pages []store.StatusPage
	dst.mustDo("GET", "/api/status-pages", nil, &pages, 200)
	p := pages[0]
	if p.CustomCSS != bp.CustomCSS || !p.ShowLatency || p.Analytics == nil || p.Analytics.Site != "durum.example.com" ||
		p.Translations["en"] != (store.PageText{Title: "Status", Footer: "Foot"}) || p.Sections[0].Titles["en"] != "Web EN" {
		t.Fatalf("geri yüklenen sayfa: %+v", p)
	}

	// Geçersiz alanlar atılır, sayfa eklenir.
	doc.StatusPages[0].Analytics = &store.PageAnalytics{Provider: "yok"}
	doc.StatusPages[0].Translations = map[string]store.PageText{"de": {Title: "x"}}
	dst.env.importDoc("/api/import?mode=replace&confirm=yes", doc, 200)
	pages = nil
	dst.mustDo("GET", "/api/status-pages", nil, &pages, 200)
	if len(pages) != 1 || pages[0].Analytics != nil || len(pages[0].Translations) != 0 || pages[0].CustomCSS == "" {
		t.Fatalf("geçersiz alanlar: %+v", pages)
	}
}
