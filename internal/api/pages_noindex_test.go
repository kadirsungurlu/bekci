package api

import (
	"fmt"
	"testing"
)

// ÜRÜN-80: "arama motorlarından gizle" açık sayfada sayfa HTML'i ve genel
// JSON yanıtı X-Robots-Tag taşır, genel yanıtta noindex alanı vardır.
func TestStatusPageNoIndex(t *testing.T) {
	pe := setupPages(t)
	m := pe.seedMonitor("A", "https://a.example.com")
	body := func(v *bool) map[string]any {
		b := map[string]any{"slug": "genel", "title": "Durum", "sections": []map[string]any{{"monitors": []map[string]any{{"id": m.ID}}}}}
		if v != nil {
			b["noindex"] = *v
		}
		return b
	}
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", body(nil), &p, 201)
	url := fmt.Sprintf("/api/status-pages/%d", p.ID)
	anon := pe.anon()
	tags := func() (string, string, bool) {
		h, _ := anon.raw("GET", "/durum/genel", "", "", nil)
		j, _ := anon.raw("GET", "/api/public/pages/genel", "", "", nil)
		var v struct {
			NoIndex bool `json:"noindex"`
		}
		anon.mustDo("GET", "/api/public/pages/genel", nil, &v, 200)
		return h.Header.Get("X-Robots-Tag"), j.Header.Get("X-Robots-Tag"), v.NoIndex
	}
	if h, j, n := tags(); h != "" || j != "" || n {
		t.Fatalf("varsayılan kapalı olmalı: %q %q %v", h, j, n)
	}
	on, off := true, false
	pe.mustDo("PUT", url, body(&on), nil, 200)
	// Alan gönderilmezse değişmez.
	pe.mustDo("PUT", url, body(nil), nil, 200)
	var got struct {
		NoIndex bool `json:"noindex"`
	}
	pe.mustDo("GET", url, nil, &got, 200)
	if !got.NoIndex {
		t.Fatal("yönetim yanıtında noindex yok")
	}
	if h, j, n := tags(); h != "noindex, nofollow" || j != "noindex, nofollow" || !n {
		t.Fatalf("açıkken başlık/alan yok: %q %q %v", h, j, n)
	}
	// Panelin kendisi etkilenmez.
	if resp, _ := anon.raw("GET", "/", "", "", nil); resp.Header.Get("X-Robots-Tag") != "" {
		t.Fatal("panel kökünde X-Robots-Tag olmamalı")
	}
	pe.mustDo("PUT", url, body(&off), nil, 200)
	if h, j, n := tags(); h != "" || j != "" || n {
		t.Fatalf("kapatınca kalktı mı: %q %q %v", h, j, n)
	}
}
