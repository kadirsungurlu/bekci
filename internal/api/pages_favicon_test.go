package api

import (
	"fmt"
	"strings"
	"testing"
)

// ÜRÜN-105: logosu olan durum sayfasının HTML'inde favicon logodur; özel alan
// adında da. Logo yoksa ve panelin kendisinde varsayılan kalır.
func TestStatusPageFavicon(t *testing.T) {
	pe := setupPages(t)
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{"slug": "genel", "title": "Durum", "custom_domain": "durum.example.com"}, &p, 201)
	anon := pe.anon()
	icon := func(path, host string) bool {
		_, b := anon.raw("GET", path, host, "", nil)
		return strings.Contains(string(b), `<link rel="icon" href="/api/public/pages/genel/logo?v=`)
	}
	if icon("/durum/genel", "") {
		t.Fatal("logo yokken favicon değişmemeli")
	}
	if resp, _ := pe.raw("PUT", fmt.Sprintf("/api/status-pages/%d/logo", p.ID), "", "image/png", pngData(100)); resp.StatusCode != 200 {
		t.Fatalf("logo yüklenemedi: %d", resp.StatusCode)
	}
	if !icon("/durum/genel", "") || !icon("/durum/genel/gecmis", "") {
		t.Fatal("durum sayfasında favicon logo olmalı")
	}
	if !icon("/", "durum.example.com") {
		t.Fatal("özel alan adında favicon logo olmalı")
	}
	if icon("/", "") {
		t.Fatal("panelin kendisi etkilenmemeli")
	}
}

func TestWithFavicon(t *testing.T) {
	in := `<head><link rel="icon" type="image/svg+xml" href="/favicon.svg" /><link rel="apple-touch-icon" href="/a.png" /></head>`
	got := string(withFavicon([]byte(in), `/x?v=1&a="`))
	want := `<head><link rel="icon" href="/x?v=1&amp;a=&#34;" /><link rel="apple-touch-icon" href="/a.png" /></head>`
	if got != want {
		t.Fatalf("\n got %s\nwant %s", got, want)
	}
	if got := string(withFavicon([]byte(`<head></head>`), "/x")); got != `<head><link rel="icon" href="/x" /></head>` {
		t.Fatal(got)
	}
}
