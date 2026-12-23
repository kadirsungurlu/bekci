package api

import (
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestManualMonitor(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var mon, web monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Elle", "type": "manual", "interval": 60,
		"max_retries": 3, "config": map[string]any{}}, &mon, 201)
	if mon.MaxRetries != 0 || mon.Target != "Elle" {
		t.Fatalf("elle izleyici ayarı: retries=%d target=%q", mon.MaxRetries, mon.Target)
	}
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "x", "type": "manual", "config": map[string]any{"url": "a"}}, nil, 400)
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Web", "type": "push", "interval": 60, "config": map[string]any{}}, &web, 201)

	path := fmt.Sprintf("/api/monitors/%d/manual", mon.ID)
	status := func() (int, string) {
		var d struct{ Monitor monitorView }
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", mon.ID), nil, &d, 200)
		return d.Monitor.Status, d.Monitor.LastMessage
	}
	openInc := func() int {
		var inc []store.Incident
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d/incidents", mon.ID), nil, &inc, 200)
		n := 0
		for _, i := range inc {
			if i.ResolvedAt == 0 {
				n++
			}
		}
		return n
	}

	e.mustDo("POST", path, map[string]any{"status": "bozuk"}, nil, 400)
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/manual", web.ID), map[string]any{"status": "up"}, nil, 400)
	e.mustDo("POST", path, map[string]any{"status": "down", "msg": "Depo bakımda"}, nil, 200)
	waitFor(t, "DOWN", func() bool { s, _ := status(); return s == store.StatusDown })
	if _, msg := status(); msg != "Depo bakımda" {
		t.Fatalf("ileti: %q", msg)
	}
	// Durum ve olay ayrı yazılır: olayı da bekle (CI'da Timescale altında yarış görüldü).
	waitFor(t, "açık olay", func() bool { return openInc() == 1 })
	e.mustDo("POST", path, map[string]any{"status": "up"}, nil, 200)
	waitFor(t, "UP", func() bool { s, _ := status(); return s == store.StatusUp })
	waitFor(t, "olay kapanması", func() bool { return openInc() == 0 })

	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", mon.ID), nil, nil, 200)
	e.mustDo("POST", path, map[string]any{"status": "down"}, nil, 409)
}
