package api

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestTimedPause(t *testing.T) {
	var s *Server
	e := newEnv(t, func(x *Server) { s = x })
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var a, b monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "A", "type": "push", "interval": 5000, "config": map[string]any{}}, &a, 201)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "B", "type": "push", "interval": 5000, "config": map[string]any{}}, &b, 201)

	// Geçersiz süreler.
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), map[string]any{"for_min": -1}, nil, 400)
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), map[string]any{"for_min": store.MaxPauseMin + 1}, nil, 400)
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), map[string]any{"x": 1}, nil, 400)

	now := time.Now().Unix()
	type pv struct {
		Active      bool  `json:"active"`
		PausedUntil int64 `json:"paused_until"`
	}
	var pa, pb pv
	get := func(id int64) pv {
		var out struct {
			Monitor pv `json:"monitor"`
		}
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", id), nil, &out, 200)
		return out.Monitor
	}
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), map[string]any{"for_min": 60}, &pa, 200)
	if pa.Active || pa.PausedUntil < now+3590 || pa.PausedUntil > now+3610 {
		t.Fatalf("süreli duraklatma yanlış: active=%v until=%d", pa.Active, pa.PausedUntil)
	}
	// Gövdesiz istek: süresiz (eski istemci, mobil).
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", b.ID), nil, &pb, 200)
	if pb.Active || pb.PausedUntil != 0 {
		t.Fatalf("süresiz duraklatma yanlış: %+v", pb.PausedUntil)
	}

	// Süre dolmadan tarama bir şey yapmaz.
	s.pauseSweep(context.Background(), time.Now())
	if pa = get(a.ID); pa.Active || pa.PausedUntil == 0 {
		t.Fatal("süre dolmadan başladı")
	}
	// Süre dolunca A başlar, B durur.
	s.pauseSweep(context.Background(), time.Now().Add(2*time.Hour))
	pa, pb = get(a.ID), get(b.ID)
	if !pa.Active || pa.PausedUntil != 0 {
		t.Fatalf("süre dolunca başlamadı: active=%v until=%d", pa.Active, pa.PausedUntil)
	}
	if pb.Active {
		t.Fatal("süresiz duraklatma başladı")
	}
	list, err := s.store.ListAuditFiltered(context.Background(), store.AuditFilter{Action: "monitor.resume"})
	if err != nil || len(list) != 1 || list[0].TargetID != a.ID || list[0].Detail != "süreli duraklatma bitti" {
		t.Fatalf("işlem kaydı yanlış: %v %+v", err, list)
	}

	// Elle başlatma süreyi siler; yeniden süresiz durdurunca eski süre geri gelmez.
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), map[string]any{"for_min": 5}, nil, 200)
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/resume", a.ID), nil, nil, 200)
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", a.ID), nil, &pa, 200)
	if pa.PausedUntil != 0 {
		t.Fatalf("eski süre kaldı: %d", pa.PausedUntil)
	}
}
