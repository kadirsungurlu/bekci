package kanal

import (
	"encoding/json"
	"testing"
)

func TestSquadcast(t *testing.T) {
	c, srv := newCapture(t)
	cfg := map[string]any{"webhook_url": srv.URL + "/v2/incidents/api/key123"}
	if err := send(t, "squadcast", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/v2/incidents/api/key123" {
		t.Errorf("yol yanlış: %s", c.path)
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "trigger" || body["event_id"] != "uptime-monitor-3" || body["message"] == "" {
		t.Errorf("gövde yanlış: %v", body)
	}
	if err := send(t, "squadcast", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "resolve" || body["event_id"] != "uptime-monitor-3" {
		t.Errorf("düzelme gövdesi yanlış: %v", body)
	}
	if _, err := (squadcast{}).Normalize(json.RawMessage(`{"webhook_url":"ftp://x"}`)); err == nil {
		t.Error("geçersiz adres kabul edildi")
	}
}

func TestRootly(t *testing.T) {
	c, srv := newCapture(t)
	old := rootlyAPI
	rootlyAPI = srv.URL + "/webhooks/incoming/generic_webhooks"
	defer func() { rootlyAPI = old }()

	cfg := map[string]any{"token": "Bearer rtok"}
	if err := send(t, "rootly", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/webhooks/incoming/generic_webhooks" || c.headers.Get("Authorization") != "Bearer rtok" {
		t.Errorf("yol/başlık yanlış: %s %q", c.path, c.headers.Get("Authorization"))
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "firing" || body["external_id"] != "uptime-monitor-3" || body["title"] == "" {
		t.Errorf("gövde yanlış: %v", body)
	}
	if err := send(t, "rootly", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "resolved" {
		t.Errorf("düzelme gövdesi yanlış: %v", body)
	}
	cfg2 := map[string]any{"url": srv.URL + "/ozel", "token": "t"}
	if err := send(t, "rootly", cfg2, downEvent); err != nil || c.path != "/ozel" {
		t.Errorf("özel adres kullanılmadı: %v %s", err, c.path)
	}
	if _, err := (rootly{}).Normalize(json.RawMessage(`{"token":""}`)); err == nil {
		t.Error("belirteçsiz kabul edildi")
	}
}
