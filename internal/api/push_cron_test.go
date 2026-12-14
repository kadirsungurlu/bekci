package api

import (
	"encoding/json"
	"net/url"
	"testing"
)

// Push cron önizlemesi: sonraki üç zaman seçilen saat diliminde; bozuk ifade 400.
// Kayıt da aynı doğrulamadan geçer.
func TestPushCronPreview(t *testing.T) {
	e := newEnv(t)
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	var ok struct {
		Next []string `json:"next"`
		TZ   string   `json:"tz"`
	}
	e.mustDo("GET", "/api/monitors/push-cron-preview?cron="+url.QueryEscape("0 2 * * *"), nil, &ok, 200)
	if len(ok.Next) != 3 || ok.TZ != "Europe/Istanbul" || ok.Next[0][11:16] != "02:00" {
		t.Fatalf("önizleme: %+v", ok)
	}
	var raw json.RawMessage
	if code := e.do("GET", "/api/monitors/push-cron-preview?cron="+url.QueryEscape("0 25 * * *"), nil, &raw); code != 400 {
		t.Errorf("geçersiz ifade 400 olmalı: %d", code)
	}
	body := map[string]any{"name": "Yedek", "type": "push", "interval": 3600, "timeout": 5, "config": map[string]any{"cron": "0 2 * *"}}
	if code := e.do("POST", "/api/monitors", body, &raw); code != 400 {
		t.Errorf("geçersiz cron kaydı 400 olmalı: %d", code)
	}
	body["config"] = map[string]any{"cron": "0 2 * * *", "tz": "UTC", "grace_sec": 600}
	var m monitorView
	e.mustDo("POST", "/api/monitors", body, &m, 201)
}
