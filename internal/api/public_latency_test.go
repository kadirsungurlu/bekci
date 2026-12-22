package api

import (
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestBuildLatencies(t *testing.T) {
	start := int64(3600 * 100)
	got := buildLatencies(map[int64][]store.Bucket{
		1: {{Time: start, PingAvg: 10}, {Time: start + 3600*23, PingAvg: 31}, {Time: start - 3600, PingAvg: 999}},
		2: {{Time: start, PingAvg: -1}},
	}, start)
	if _, ok := got[2]; ok {
		t.Fatal("ölçümsüz monitör olmamalı")
	}
	l := got[1]
	if l == nil || len(l.Points) != publicHours || l.Points[0] != 10 || l.Points[23] != 31 || l.Points[1] != -1 {
		t.Fatalf("noktalar: %+v", l)
	}
	if l.AvgMs != 21 || l.MaxMs != 31 {
		t.Fatalf("avg/max: %d %d", l.AvgMs, l.MaxMs)
	}
}

func TestStatusPageLatency(t *testing.T) {
	pe := setupPages(t)
	a := pe.seedMonitor("A", "https://a.example.com")
	now := pe.s.now().Unix()
	// Atım içinde bulunulan saatte olmalı: now-120 saat başındaki ilk iki
	// dakikada önceki saate düşüyordu (CI 23:00:10'da kırıldı).
	pe.beat(a.ID, now-now%3600, store.StatusUp)
	body := func(show bool) map[string]any {
		return map[string]any{"slug": "genel", "title": "Durum", "show_latency": show,
			"sections": []map[string]any{{"monitors": []map[string]any{{"id": a.ID}}}}}
	}
	var p pageResp
	pe.mustDo("POST", "/api/status-pages", body(false), &p, 201)
	type pub struct {
		ShowLatency bool `json:"show_latency"`
		Sections    []struct {
			Monitors []struct {
				Target  string         `json:"target"`
				Latency *publicLatency `json:"latency"`
			} `json:"monitors"`
		} `json:"sections"`
	}
	var v pub
	pe.mustDo("GET", "/api/public/pages/genel", nil, &v, 200)
	if v.ShowLatency || v.Sections[0].Monitors[0].Latency != nil {
		t.Fatalf("kapalıyken gecikme gelmemeli: %+v", v)
	}
	pe.mustDo("PUT", fmt.Sprintf("/api/status-pages/%d", p.ID), body(true), nil, 200)
	v = pub{}
	pe.mustDo("GET", "/api/public/pages/genel", nil, &v, 200)
	m := v.Sections[0].Monitors[0]
	if !v.ShowLatency || m.Latency == nil || m.Latency.AvgMs != 5 || m.Latency.Points[publicHours-1] != 5 {
		t.Fatalf("gecikme: %+v %+v", v.ShowLatency, m.Latency)
	}
	if m.Target != "" {
		t.Fatalf("hedef sızmamalı: %q", m.Target)
	}
	var prev struct {
		Monitors map[string]struct {
			Latency *publicLatency `json:"latency"`
		} `json:"monitors"`
	}
	pe.mustDo("POST", "/api/status-pages/preview-data", map[string]any{"monitor_ids": []int64{a.ID}, "show_latency": true}, &prev, 200)
	if prev.Monitors[fmt.Sprint(a.ID)].Latency == nil {
		t.Fatal("önizlemede gecikme yok")
	}
}
