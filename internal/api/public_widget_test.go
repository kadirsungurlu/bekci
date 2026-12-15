package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
)

func TestPublicWidget(t *testing.T) {
	pe := setupPages(t)
	ctx := context.Background()
	st := pe.s.store
	a := pe.seedMonitor("Dahili API", "https://10.0.0.5/saglik")
	b := pe.seedMonitor("Web", "https://example.com")
	now := pe.s.now().Unix()
	pe.beat(a.ID, now-30, 0)
	pe.beat(b.ID, now-30, 1)
	st.OpenIncident(ctx, a.ID, now-600, "10.0.0.5 bağlantı reddedildi")

	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{
		"slug": "genel", "title": "Acme </script>", "lang": "tr",
		"sections": []map[string]any{{"title": "Servisler", "monitors": []map[string]any{{"id": a.ID, "name": "API"}, {"id": b.ID}}}},
	}, &p, 201)

	anon := pe.anon()
	resp, body := anon.raw("GET", "/durum/genel/widget.js", "", "", nil)
	js := string(body)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/javascript") || resp.Header.Get("Cache-Control") != "public, max-age=60" {
		t.Fatalf("widget.js: %d %s %s", resp.StatusCode, resp.Header.Get("Content-Type"), js)
	}
	for _, want := range []string{`"state":"partial"`, `"text":"Kısmi kesinti"`, `"url":"https://uptime.test/durum/genel"`, `\u003c/script\u003e`, "attachShadow", "adoptedStyleSheets"} {
		if !strings.Contains(js, want) {
			t.Errorf("widget.js içinde %q yok:\n%s", want, js)
		}
	}
	for _, bad := range []string{"10.0.0.5", "bağlantı reddedildi", "Dahili API", "</script>", "innerHTML", "eval("} {
		if strings.Contains(js, bad) {
			t.Errorf("widget.js içinde %q olmamalı", bad)
		}
	}
	if !strings.Contains(js, `"incident":"`) {
		t.Errorf("açık olay başlığı yok: %s", js)
	}

	resp, body = anon.raw("GET", "/durum/genel/rozet.svg?lang=en&label=Acme", "", "", nil)
	svg := string(body)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "image/svg+xml") ||
		!strings.Contains(svg, "Partial outage") || !strings.Contains(svg, "Acme") || !strings.Contains(svg, "#dfb317") {
		t.Fatalf("rozet.svg: %d %s", resp.StatusCode, svg)
	}
	if resp, _ := anon.raw("GET", "/durum/genel/rozet.svg?style=bozuk", "", "", nil); resp.StatusCode != 400 {
		t.Errorf("geçersiz stil 400 olmalı: %d", resp.StatusCode)
	}
	if resp, _ := anon.raw("GET", "/durum/yok/widget.js", "", "", nil); resp.StatusCode != 404 {
		t.Errorf("olmayan sayfa 404 olmalı: %d", resp.StatusCode)
	}

	upd := func(m map[string]any) map[string]any {
		base := map[string]any{"slug": "genel", "title": "Acme", "sections": []map[string]any{{"title": "S", "monitors": []map[string]any{{"id": b.ID}}}}}
		for k, v := range m {
			base[k] = v
		}
		return base
	}
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), upd(map[string]any{"published": true}), nil, 200)
	_, body = anon.raw("GET", "/durum/genel/widget.js", "", "", nil)
	if !strings.Contains(string(body), `"state":"up"`) || !strings.Contains(string(body), "Tüm sistemler çalışıyor") {
		t.Errorf("yalnız çalışan monitörle up bekleniyordu: %s", body)
	}
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), upd(map[string]any{"published": false}), nil, 200)
	for _, path := range []string{"/durum/genel/widget.js", "/durum/genel/rozet.svg"} {
		if resp, _ := anon.raw("GET", path, "", "", nil); resp.StatusCode != 404 {
			t.Errorf("yayında olmayan sayfa %s 404 olmalı: %d", path, resp.StatusCode)
		}
	}
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), upd(map[string]any{"published": true, "password": "gizli-sifre"}), nil, 200)
	anon.raw("POST", "/api/public/pages/genel/unlock", "", "application/json", []byte(`{"password":"gizli-sifre"}`))
	for _, path := range []string{"/durum/genel/widget.js", "/durum/genel/rozet.svg"} {
		if resp, _ := anon.raw("GET", path, "", "", nil); resp.StatusCode != 404 {
			t.Errorf("parolalı sayfa %s açılmış olsa da 404 olmalı: %d", path, resp.StatusCode)
		}
	}
}
