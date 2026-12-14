package api

import (
	"encoding/json"
	"fmt"
	"testing"
)

func (e *env) monitorDependsOn(id int64) int64 {
	e.t.Helper()
	var m struct {
		Monitor struct {
			DependsOn int64 `json:"depends_on"`
		} `json:"monitor"`
	}
	e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", id), nil, &m, 200)
	return m.Monitor.DependsOn
}

// Üst monitör seçimi: var olmalı, kendisi olmamalı, döngü kurmamalı; alan
// gönderilmeyen güncelleme bağı korur, üst silinince bağ boşalır.
func TestMonitorDependsOn(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	body := func(name string, dep any) map[string]any {
		b := map[string]any{"name": name, "type": "push", "interval": 3600, "timeout": 5, "config": map[string]any{}}
		if dep != nil {
			b["depends_on"] = dep
		}
		return b
	}
	var a, b, c monitorView
	e.mustDo("POST", "/api/monitors", body("A", nil), &a, 201)
	e.mustDo("POST", "/api/monitors", body("B", a.ID), &b, 201)
	e.mustDo("POST", "/api/monitors", body("C", b.ID), &c, 201)
	if got := e.monitorDependsOn(b.ID); got != a.ID {
		t.Fatalf("depends_on: %d", got)
	}

	var raw json.RawMessage
	for _, tc := range []struct {
		id  int64
		dep int64
	}{{a.ID, a.ID}, {a.ID, c.ID}, {a.ID, b.ID}, {b.ID, 999999}} {
		if code := e.do("PUT", fmt.Sprintf("/api/monitors/%d", tc.id), body("x", tc.dep), &raw); code != 400 {
			t.Fatalf("%d -> %d: kod %d", tc.id, tc.dep, code)
		}
	}
	if code := e.do("POST", "/api/monitors", body("D", 999999), &raw); code != 400 {
		t.Fatalf("var olmayan üst: kod %d", code)
	}

	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", c.ID), body("C2", nil), nil, 200)
	if got := e.monitorDependsOn(c.ID); got != b.ID {
		t.Fatalf("alan yokken bağ korunmalı: %d", got)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", c.ID), body("C3", 0), nil, 200)
	if got := e.monitorDependsOn(c.ID); got != 0 {
		t.Fatalf("0 bağı kaldırmalı: %d", got)
	}
	e.mustDo("DELETE", fmt.Sprintf("/api/monitors/%d", a.ID), nil, nil, 200)
	if got := e.monitorDependsOn(b.ID); got != 0 {
		t.Fatalf("üst silinince bağ boşalmalı: %d", got)
	}
}
