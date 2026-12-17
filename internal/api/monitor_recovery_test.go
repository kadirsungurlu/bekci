package api

import (
	"fmt"
	"testing"
)

// ÜRÜN-113: düzelme onayı 0-10 doğrulanır, kaydedilir; alan gönderilmeyen
// düzenleme (eski istemci, mobil) değeri korur.
func TestMonitorRecoveryRetries(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	body := func(name string, rr any) map[string]any {
		b := map[string]any{"name": name, "type": "push", "interval": 5000, "config": map[string]any{}}
		if rr != nil {
			b["recovery_retries"] = rr
		}
		return b
	}
	e.mustDo("POST", "/api/monitors", body("K", 11), nil, 400)
	e.mustDo("POST", "/api/monitors", body("K", -1), nil, 400)
	var a monitorView
	e.mustDo("POST", "/api/monitors", body("A", 3), &a, 201)
	get := func() int {
		var out struct {
			Monitor struct {
				RecoveryRetries int `json:"recovery_retries"`
			} `json:"monitor"`
		}
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", a.ID), nil, &out, 200)
		return out.Monitor.RecoveryRetries
	}
	if got := get(); got != 3 {
		t.Fatalf("kayıt: %d", got)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A2", nil), nil, 200)
	if got := get(); got != 3 {
		t.Fatalf("alan yokken korunmalı: %d", got)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A3", 0), nil, 200)
	if got := get(); got != 0 {
		t.Fatalf("0 yazılmalı: %d", got)
	}
}
