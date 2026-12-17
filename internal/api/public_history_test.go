package api

import (
	"context"
	"fmt"
	"strings"
	"testing"
	"time"
)

// ÜRÜN-93: olay geçmişi arşivi pencere dışındaki eski olayları ay ay verir;
// başka monitörün olayı, neden yazılmaz; geçersiz ay 400; olaylar gizliyse
// 404; şifreli sayfa çerezsiz 401; /durum/<ad>/gecmis arayüzü açılır.
func TestPublicHistory(t *testing.T) {
	pe := setupPages(t)
	ctx := context.Background()
	st := pe.s.store
	a := pe.seedMonitor("Dahili API", "https://a.example.com")
	other := pe.seedMonitor("Sayfada değil", "https://b.example.com")
	loc := st.Location()
	now := pe.s.now().In(loc)
	old := time.Date(now.Year(), now.Month()-7, 10, 12, 0, 0, 0, loc)
	st.OpenIncident(ctx, a.ID, old.Unix(), "gizli neden")
	st.ResolveIncident(ctx, a.ID, old.Unix()+1800)
	st.OpenIncident(ctx, other.ID, old.Unix()+60, "başka")
	st.ResolveIncident(ctx, other.ID, old.Unix()+120)

	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{
		"slug": "genel", "title": "Genel",
		"sections": []map[string]any{{"monitors": []map[string]any{{"id": a.ID, "name": "API"}}}},
	}, &p, 201)
	anon := pe.anon()
	type hist struct {
		Month     string `json:"month"`
		Oldest    string `json:"oldest"`
		Incidents []struct {
			Monitor    string `json:"monitor"`
			StartedAt  int64  `json:"started_at"`
			ResolvedAt int64  `json:"resolved_at"`
		} `json:"incidents"`
	}
	month := old.Format("2006-01")
	var h hist
	anon.mustDo("GET", "/api/public/pages/genel/history?month="+month, nil, &h, 200)
	if h.Month != month || h.Oldest != month || len(h.Incidents) != 1 || h.Incidents[0].Monitor != "API" || h.Incidents[0].ResolvedAt == 0 {
		t.Fatalf("eski ay yanlış: %+v", h)
	}
	_, body := anon.raw("GET", "/api/public/pages/genel/history?month="+month, "", "", nil)
	for _, s := range []string{"gizli neden", "Dahili API", "Sayfada değil"} {
		if strings.Contains(string(body), s) {
			t.Errorf("yanıtta %q olmamalı: %s", s, body)
		}
	}
	// Varsayılan: bu ay (olay yok).
	anon.mustDo("GET", "/api/public/pages/genel/history", nil, &h, 200)
	if h.Month != now.Format("2006-01") || len(h.Incidents) != 0 || h.Oldest != month {
		t.Fatalf("bu ay yanlış: %+v", h)
	}
	for _, bad := range []string{"2026-13", "x", "1999-01"} {
		anon.mustDo("GET", "/api/public/pages/genel/history?month="+bad, nil, nil, 400)
	}
	anon.mustDo("GET", "/api/public/pages/yok/history", nil, nil, 404)
	if resp, _ := anon.raw("GET", "/durum/genel/gecmis", "", "", nil); resp.StatusCode != 200 {
		t.Fatalf("/durum/genel/gecmis: %d", resp.StatusCode)
	}
	if resp, _ := anon.raw("GET", "/durum/yok/gecmis", "", "", nil); resp.StatusCode != 404 {
		t.Fatalf("/durum/yok/gecmis: %d", resp.StatusCode)
	}
	url := fmt.Sprintf("/api/status-pages/%d", p.ID)
	pb := func(extra map[string]any) map[string]any {
		b := map[string]any{"slug": "genel", "title": "Genel", "published": true,
			"sections": []map[string]any{{"monitors": []map[string]any{{"id": a.ID, "name": "API"}}}}}
		for k, v := range extra {
			b[k] = v
		}
		return b
	}
	pe.mustDo("PUT", url, pb(map[string]any{"password": "gizli-sifre"}), nil, 200)
	anon.mustDo("GET", "/api/public/pages/genel/history", nil, nil, 401)
	pe.mustDo("PUT", url, pb(map[string]any{"password": "", "show_incidents": false}), nil, 200)
	anon.mustDo("GET", "/api/public/pages/genel/history", nil, nil, 404)
}
