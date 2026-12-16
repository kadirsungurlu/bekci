package api

import (
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestCleanAnalytics(t *testing.T) {
	ok := []store.PageAnalytics{
		{Provider: "plausible", Site: "Status.Example.com"},
		{Provider: "plausible", Site: "status.example.com", Host: "https://stats.example.com/"},
		{Provider: "umami", Site: "8f3c2a10-1b2c-4d5e-8f90-123456789abc"},
		{Provider: "ga4", Site: "g-ABC123XYZ"},
	}
	for _, a := range ok {
		if _, err := cleanAnalytics(&a); err != nil {
			t.Errorf("geçmeliydi %+v: %v", a, err)
		}
	}
	bad := []store.PageAnalytics{
		{Provider: "matomo", Site: "1"},
		{Provider: "plausible", Site: "a b"},
		{Provider: "plausible", Site: "x.com", Host: "http://stats.example.com"},
		{Provider: "plausible", Site: "x.com", Host: "https://stats.example.com/js"},
		{Provider: "plausible", Site: "x.com", Host: "https://*.example.com"},
		{Provider: "plausible", Site: "x.com", Host: "https://u:p@stats.example.com"},
		{Provider: "umami", Site: "123"},
		{Provider: "ga4", Site: "UA-1234-1"},
		{Provider: "ga4", Site: "G-ABC123", Host: "https://x.example.com"},
	}
	for _, a := range bad {
		if _, err := cleanAnalytics(&a); err == nil {
			t.Errorf("reddedilmeliydi %+v", a)
		}
	}
	if a, _ := cleanAnalytics(&store.PageAnalytics{}); a != nil {
		t.Fatal("boş sağlayıcı kapalı olmalı")
	}
}

func TestStatusPageAnalytics(t *testing.T) {
	pe := setupPages(t)
	m := pe.seedMonitor("A", "https://a.example.com")
	body := func(a any) map[string]any {
		b := map[string]any{"slug": "genel", "title": "Durum", "sections": []map[string]any{{"monitors": []map[string]any{{"id": m.ID}}}}}
		if a != nil {
			b["analytics"] = a
		}
		return b
	}
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", body(nil), &p, 201)
	url := fmt.Sprintf("/api/status-pages/%d", p.ID)
	anon := pe.anon()
	csp := func() string {
		resp, _ := anon.raw("GET", "/durum/genel", "", "", nil)
		return resp.Header.Get("Content-Security-Policy")
	}
	base := csp()
	if strings.Contains(base, "plausible") || !strings.Contains(base, "script-src") && !strings.Contains(base, "default-src 'self'") {
		t.Fatalf("taban CSP beklenmedik: %s", base)
	}
	pe.mustDo("PUT", url, body(map[string]any{"provider": "ga4", "site": "UA-1"}), nil, 400)
	pe.mustDo("PUT", url, body(map[string]any{"provider": "plausible", "site": "status.example.com", "host": "https://stats.example.com"}), nil, 200)
	// Alan gönderilmezse değişmez.
	pe.mustDo("PUT", url, body(nil), nil, 200)
	var pub struct {
		Analytics *analyticsScript `json:"analytics"`
	}
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if pub.Analytics == nil || pub.Analytics.Src != "https://stats.example.com/js/script.js" || pub.Analytics.Site != "status.example.com" {
		t.Fatalf("genel yanıtta analitik yanlış: %+v", pub.Analytics)
	}
	if c := csp(); !strings.Contains(c, "script-src 'self' https://stats.example.com;") || !strings.Contains(c, "connect-src 'self' https://stats.example.com;") {
		t.Fatalf("durum sayfası CSP genişlemedi: %s", c)
	}
	// Yönetim paneli genişlemez.
	if resp, _ := anon.raw("GET", "/", "", "", nil); strings.Contains(resp.Header.Get("Content-Security-Policy"), "stats.example.com") {
		t.Fatal("panel CSP'si genişlememeli")
	}
	pe.mustDo("PUT", url, body(map[string]any{"provider": "ga4", "site": "G-TEST1234"}), nil, 200)
	if c := csp(); !strings.Contains(c, "https://www.googletagmanager.com") || strings.Contains(c, "stats.example.com") || strings.Contains(c, "unsafe-inline';") && strings.Contains(c, "script-src 'self' 'unsafe-inline'") {
		t.Fatalf("GA4 CSP yanlış: %s", c)
	}
	pe.mustDo("PUT", url, body(map[string]any{"provider": ""}), nil, 200)
	pub.Analytics = nil
	pe.mustDo("GET", "/api/public/pages/genel", nil, &pub, 200)
	if pub.Analytics != nil {
		t.Fatalf("kapatılınca yanıtta olmamalı: %+v", pub.Analytics)
	}
	if c := csp(); c != base {
		t.Fatalf("kapatılınca taban CSP dönmeli: %s", c)
	}
}
