package api

import (
	"fmt"
	"testing"
)

// ÜRÜN-58: runbook adresi doğrulanır, kaydedilir; alan gönderilmeyen
// düzenleme (eski istemci, mobil) adresi korur, "" kaldırır.
func TestMonitorRunbookURL(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	body := func(name string, rb any) map[string]any {
		b := map[string]any{"name": name, "type": "push", "interval": 5000, "config": map[string]any{}, "description": "DB ana düğümü"}
		if rb != nil {
			b["runbook_url"] = rb
		}
		return b
	}
	for _, bad := range []string{"ftp://x.com/a", "javascript:alert(1)", "https://", "/yerel/yol", "https://x.com/a b"} {
		e.mustDo("POST", "/api/monitors", body("K", bad), nil, 400)
	}
	var a monitorView
	e.mustDo("POST", "/api/monitors", body("A", " https://wiki.ornek.com/runbook/db "), &a, 201)
	get := func() string {
		var out struct {
			Monitor struct {
				RunbookURL string `json:"runbook_url"`
			} `json:"monitor"`
		}
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", a.ID), nil, &out, 200)
		return out.Monitor.RunbookURL
	}
	if got := get(); got != "https://wiki.ornek.com/runbook/db" {
		t.Fatalf("kayıt: %q", got)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A2", nil), nil, 200)
	if got := get(); got != "https://wiki.ornek.com/runbook/db" {
		t.Fatalf("alan yokken korunmalı: %q", got)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A3", ""), nil, 200)
	if got := get(); got != "" {
		t.Fatalf("boş kaldırmalı: %q", got)
	}
}
