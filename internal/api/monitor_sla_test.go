package api

import (
	"strconv"
	"testing"
)

// ÜRÜN-48: SLA hedefi kaydetme, doğrulama ve bütçe hesabı.
func TestMonitorSLA(t *testing.T) {
	e, _ := setupAdminSrv(t)
	var m monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Site", "type": "http", "interval": 86400,
		"config": map[string]any{"url": "http://127.0.0.1:1/"}}, &m, 201)
	p := "/api/monitors/" + strconv.FormatInt(m.ID, 10)
	for _, bad := range []map[string]any{{"target": 80}, {"target": 100}, {"target": 99.9, "window_days": 14}} {
		e.mustDo("PUT", p+"/sla", bad, nil, 400)
	}
	var got struct {
		SLA *slaView `json:"sla"`
	}
	e.mustDo("PUT", p+"/sla", map[string]any{"target": 99.9, "window_days": 30}, &got, 200)
	if got.SLA == nil || got.SLA.Target != 99.9 || got.SLA.WindowDays != 30 || got.SLA.AllowedMin != 43.2 {
		t.Fatalf("sla: %+v", got.SLA)
	}
	got.SLA = nil
	e.mustDo("GET", p, nil, &got, 200)
	if got.SLA == nil || got.SLA.Target != 99.9 {
		t.Fatalf("ayrıntıda sla yok: %+v", got.SLA)
	}
	e.mustDo("PUT", p+"/sla", map[string]any{"target": 0}, nil, 200)
	got.SLA = nil
	e.mustDo("GET", p, nil, &got, 200)
	if got.SLA != nil {
		t.Fatalf("kaldırılan hedef hâlâ var: %+v", got.SLA)
	}
}

func TestComputeSLA(t *testing.T) {
	// %99 hedef, 1000 denetimde 5 hata: uptime %99.5, bütçenin yarısı kaldı.
	v := computeSLA(99, 30, 995, 5)
	if v.LeftPct == nil || *v.LeftPct != 50 || v.State != "ok" || *v.UsedMin != 216 || v.AllowedMin != 432 {
		t.Fatalf("yarı: %+v", v)
	}
	if v := computeSLA(99, 30, 980, 20); *v.LeftPct != -100 || v.State != "exhausted" {
		t.Fatalf("aşıldı: %+v", v)
	}
	if v := computeSLA(99, 30, 992, 8); v.State != "low" {
		t.Fatalf("az: %+v", v)
	}
}
