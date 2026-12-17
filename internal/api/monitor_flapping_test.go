package api

import (
	"fmt"
	"testing"
)

// ÜRÜN-114: kararsızlık eşiği 0 ya da 3-20, pencere 0 ya da 5-1440;
// alan gönderilmeyen düzenleme değeri korur.
func TestMonitorFlapping(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	body := func(name string, fc, fw any) map[string]any {
		b := map[string]any{"name": name, "type": "push", "interval": 5000, "config": map[string]any{}}
		if fc != nil {
			b["flap_changes"] = fc
		}
		if fw != nil {
			b["flap_window_min"] = fw
		}
		return b
	}
	e.mustDo("POST", "/api/monitors", body("K", 2, nil), nil, 400)
	e.mustDo("POST", "/api/monitors", body("K", 21, nil), nil, 400)
	e.mustDo("POST", "/api/monitors", body("K", 5, 4), nil, 400)
	e.mustDo("POST", "/api/monitors", body("K", 5, 1441), nil, 400)
	var a monitorView
	e.mustDo("POST", "/api/monitors", body("A", 5, 60), &a, 201)
	get := func() (int, int) {
		var out struct {
			Monitor struct {
				FC int `json:"flap_changes"`
				FW int `json:"flap_window_min"`
			} `json:"monitor"`
		}
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", a.ID), nil, &out, 200)
		return out.Monitor.FC, out.Monitor.FW
	}
	if fc, fw := get(); fc != 5 || fw != 60 {
		t.Fatalf("kayıt: %d %d", fc, fw)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A2", nil, nil), nil, 200)
	if fc, fw := get(); fc != 5 || fw != 60 {
		t.Fatalf("alan yokken korunmalı: %d %d", fc, fw)
	}
	e.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", a.ID), body("A3", 0, 0), nil, 200)
	if fc, fw := get(); fc != 0 || fw != 0 {
		t.Fatalf("0 yazılmalı: %d %d", fc, fw)
	}
}
