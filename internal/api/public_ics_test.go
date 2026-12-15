package api

import (
	"fmt"
	"strings"
	"testing"
	"time"
)

// TestPublicICS: bakım takvimi sayfadaki monitörleri etkileyen bakımları
// açılmış tekrarlar olarak verir; başka monitörün bakımı yoktur; UID
// kararlıdır; satırlar CRLF ve 75 sekizlide katlanır; kaçış yapılır;
// şifreli sayfa 404.
func TestPublicICS(t *testing.T) {
	pe := setupPages(t)
	a := pe.seedMonitor("API", "https://api.example.com")
	other := pe.seedMonitor("Başka", "https://b.example.com")
	now := pe.s.now()
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{
		"slug": "genel", "title": "Genel", "lang": "tr", "published": true,
		"sections": []map[string]any{{"title": "S", "monitors": []map[string]any{{"id": a.ID}}}},
	}, &p, 201)
	long := strings.Repeat("çok uzun açıklama, noktalı; virgüllü ", 6) + "\nikinci satır"
	f := func(d time.Duration) string { return now.UTC().Add(d).Format("2006-01-02T15:04") }
	pe.mustDo("POST", "/api/maintenance", map[string]any{"title": "Disk; değişimi", "description": long, "strategy": "once", "timezone": "UTC",
		"start": f(2 * time.Hour), "end": f(3 * time.Hour), "monitor_ids": []int64{a.ID}}, nil, 201)
	pe.mustDo("POST", "/api/maintenance", map[string]any{"title": "Gizli", "strategy": "once", "timezone": "UTC",
		"start": f(2 * time.Hour), "end": f(3 * time.Hour), "monitor_ids": []int64{other.ID}}, nil, 201)
	pe.mustDo("POST", "/api/maintenance", map[string]any{"title": "Gecelik", "strategy": "recurring_daily", "timezone": "UTC",
		"start_time": "02:00", "end_time": "03:00", "all_monitors": true}, nil, 201)
	pe.mustDo("POST", "/api/maintenance", map[string]any{"title": "Eski", "strategy": "once", "timezone": "UTC",
		"start": f(-30 * 24 * time.Hour), "end": f(-29 * 24 * time.Hour), "all_monitors": true}, nil, 201)

	anon := pe.anon()
	var first string
	for _, path := range []string{"/durum/genel/bakim.ics", "/api/public/pages/genel/bakim.ics"} {
		resp, body := anon.raw("GET", path, "", "", nil)
		if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "text/calendar") {
			t.Fatalf("%s: %d %s %s", path, resp.StatusCode, resp.Header.Get("Content-Type"), body)
		}
		first = string(body)
	}
	ics := first
	if !strings.HasPrefix(ics, "BEGIN:VCALENDAR\r\n") || !strings.HasSuffix(ics, "END:VCALENDAR\r\n") {
		t.Fatalf("çerçeve: %q", ics[:40])
	}
	for _, l := range strings.Split(strings.TrimSuffix(ics, "\r\n"), "\r\n") {
		if len(l) > 75 {
			t.Errorf("katlanmamış satır (%d): %q", len(l), l)
		}
	}
	if strings.Contains(strings.ReplaceAll(ics, "\r\n", ""), "\n") {
		t.Error("CRLF dışında satır sonu var")
	}
	unfolded := strings.ReplaceAll(ics, "\r\n ", "")
	if !strings.Contains(unfolded, `SUMMARY:Disk\; değişimi`) || !strings.Contains(unfolded, `açıklama\, noktalı\; virgüllü`) ||
		!strings.Contains(unfolded, `\nikinci satır\n\nEtkilenen: API.`) {
		t.Errorf("kaçış/açıklama:\n%s", unfolded)
	}
	if strings.Contains(unfolded, "Gizli") || strings.Contains(unfolded, "SUMMARY:Eski") {
		t.Errorf("sayfa dışı ya da eski bakım yazılmamalı")
	}
	if n := strings.Count(unfolded, "SUMMARY:Gecelik"); n != icsPerWindow {
		t.Errorf("günlük bakım %d tekrar, beklenen %d", n, icsPerWindow)
	}
	// UID kararlı: aynı istek aynı UID'leri verir.
	_, again := anon.raw("GET", "/durum/genel/bakim.ics", "", "", nil)
	uids := func(s string) string {
		var u []string
		for _, l := range strings.Split(strings.ReplaceAll(s, "\r\n ", ""), "\r\n") {
			if strings.HasPrefix(l, "UID:") {
				u = append(u, l)
			}
		}
		return strings.Join(u, ",")
	}
	if uids(ics) != uids(string(again)) || !strings.Contains(ics, "@genel") {
		t.Error("UID kararlı değil")
	}

	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), map[string]any{
		"slug": "genel", "title": "Genel", "published": true, "password": "gizli-sifre",
		"sections": []map[string]any{{"title": "S", "monitors": []map[string]any{{"id": a.ID}}}},
	}, nil, 200)
	if resp, _ := anon.raw("GET", "/durum/genel/bakim.ics", "", "", nil); resp.StatusCode != 404 {
		t.Errorf("şifreli sayfa 404 olmalı: %d", resp.StatusCode)
	}
}
