package api

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestPublicStatuspage(t *testing.T) {
	pe := setupPages(t)
	ctx := context.Background()
	a := pe.seedMonitor("Dahili API", "https://10.0.0.5/saglik")
	b := pe.seedMonitor("Web", "https://example.com")
	now := pe.s.now()
	pe.beat(a.ID, now.Unix()-30, 0)
	pe.beat(b.ID, now.Unix()-30, 1)
	pe.s.store.OpenIncident(ctx, a.ID, now.Unix()-600, "10.0.0.5 bağlantı reddedildi")

	var p pageResp
	pe.mustDo("POST", "/api/status-pages", map[string]any{
		"slug": "genel", "title": "Acme", "lang": "tr", "published": true,
		"sections": []map[string]any{{"title": "Servisler", "monitors": []map[string]any{{"id": a.ID, "name": "API"}, {"id": b.ID}}}},
	}, &p, 201)
	pe.mustDo("POST", "/api/incidents", map[string]any{"title": "Sağlayıcı yavaş", "severity": "minor", "page_id": p.ID,
		"monitor_ids": []int64{b.ID}, "body": "İnceliyoruz"}, nil, 201)
	f := func(d time.Duration) string { return now.UTC().Add(d).Format("2006-01-02T15:04") }
	pe.mustDo("POST", "/api/maintenance", map[string]any{"title": "Disk değişimi", "description": "Yarım saat", "strategy": "once",
		"timezone": "UTC", "start": f(2 * time.Hour), "end": f(3 * time.Hour), "monitor_ids": []int64{b.ID}}, nil, 201)

	anon := pe.anon()
	resp, body := anon.raw("GET", "/durum/genel/api/v2/summary.json", "", "", nil)
	if resp.StatusCode != 200 || !strings.HasPrefix(resp.Header.Get("Content-Type"), "application/json") ||
		resp.Header.Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("summary: %d %v %s", resp.StatusCode, resp.Header, body)
	}
	for _, bad := range []string{"10.0.0.5", "bağlantı reddedildi", "Dahili API"} {
		if strings.Contains(string(body), bad) {
			t.Errorf("özette %q olmamalı", bad)
		}
	}
	var sm spSummary
	if err := json.Unmarshal(body, &sm); err != nil {
		t.Fatal(err)
	}
	if sm.Page.ID != "genel" || sm.Page.Name != "Acme" || sm.Page.URL != "https://uptime.test/durum/genel" || sm.Page.UpdatedAt == "" {
		t.Errorf("page: %+v", sm.Page)
	}
	if sm.Status.Indicator != "minor" || sm.Status.Description != "Partial System Outage" {
		t.Errorf("status: %+v", sm.Status)
	}
	if len(sm.Components) != 3 || !sm.Components[0].Group || sm.Components[0].Status != "major_outage" ||
		strings.Join(sm.Components[0].Components, ",") != "g1-1,g1-2" ||
		sm.Components[1].Name != "API" || sm.Components[1].Status != "major_outage" || *sm.Components[1].GroupID != "g1" ||
		sm.Components[2].Name != "Web" || sm.Components[2].Status != "operational" {
		t.Errorf("components: %+v", sm.Components)
	}
	if len(sm.Incidents) != 2 {
		t.Fatalf("incidents: %+v", sm.Incidents)
	}
	var manual, mon *spIncident
	for i := range sm.Incidents {
		if sm.Incidents[i].Impact == "minor" {
			manual = &sm.Incidents[i]
		} else {
			mon = &sm.Incidents[i]
		}
	}
	if manual == nil || manual.Name != "Sağlayıcı yavaş" || manual.Status != "investigating" || len(manual.IncidentUpdates) != 1 ||
		manual.IncidentUpdates[0].Body != "İnceliyoruz" || len(manual.Components) != 1 || manual.Components[0].ID != "g1-2" {
		t.Errorf("elle olay: %+v", manual)
	}
	if mon == nil || mon.Name != "API" || mon.Impact != "major" || len(mon.Components) != 1 || mon.Components[0].ID != "g1-1" {
		t.Errorf("izleyici olayı: %+v", mon)
	}
	if len(sm.ScheduledMaintenances) != 1 || sm.ScheduledMaintenances[0].Status != "scheduled" ||
		sm.ScheduledMaintenances[0].ScheduledFor == nil || sm.ScheduledMaintenances[0].Impact != "maintenance" ||
		len(sm.ScheduledMaintenances[0].Components) != 1 || sm.ScheduledMaintenances[0].IncidentUpdates[0].Body != "Yarım saat" {
		t.Errorf("bakım: %+v", sm.ScheduledMaintenances)
	}

	resp, body = anon.raw("GET", "/durum/genel/api/v2/status.json", "", "", nil)
	if resp.StatusCode != 200 || strings.Contains(string(body), "components") || !strings.Contains(string(body), `"indicator":"minor"`) {
		t.Fatalf("status.json: %d %s", resp.StatusCode, body)
	}
	if resp, _ := anon.raw("GET", "/durum/yok/api/v2/summary.json", "", "", nil); resp.StatusCode != 404 {
		t.Errorf("olmayan sayfa 404 olmalı: %d", resp.StatusCode)
	}
	pe.mustDo("PUT", "/api/status-pages/"+itoa(p.ID), map[string]any{"slug": "genel", "title": "Acme", "lang": "tr", "published": true,
		"password": "gizli-parola-1", "sections": []map[string]any{{"title": "Servisler", "monitors": []map[string]any{{"id": a.ID}}}}}, nil, 200)
	if resp, _ := anon.raw("GET", "/durum/genel/api/v2/status.json", "", "", nil); resp.StatusCode != 404 {
		t.Errorf("parolalı sayfa 404 olmalı: %d", resp.StatusCode)
	}
}
