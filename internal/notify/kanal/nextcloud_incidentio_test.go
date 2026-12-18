package kanal

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"strings"
	"testing"
)

func TestIncidentio(t *testing.T) {
	c, srv := newCapture(t)
	old := incidentioAPI
	incidentioAPI = srv.URL + "/v2/alert_events/http/"
	defer func() { incidentioAPI = old }()

	cfg := map[string]any{"source_id": "https://api.incident.io/v2/alert_events/http/01ABCDEF", "token": "Bearer tok123"}
	if err := send(t, "incidentio", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/v2/alert_events/http/01ABCDEF" || c.headers.Get("Authorization") != "Bearer tok123" {
		t.Errorf("yol/başlık yanlış: %s %q", c.path, c.headers.Get("Authorization"))
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "firing" || body["deduplication_key"] != "uptime-monitor-3" || body["title"] == "" {
		t.Errorf("gövde yanlış: %v", body)
	}
	if err := send(t, "incidentio", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["status"] != "resolved" || body["deduplication_key"] != "uptime-monitor-3" {
		t.Errorf("düzelme gövdesi yanlış: %v", body)
	}
}

func TestNextcloudTalk(t *testing.T) {
	c, srv := newCapture(t)
	secret := strings.Repeat("s", 40)
	cfg := map[string]any{"server_url": srv.URL + "/index.php/call/abcd1234", "secret": secret}
	if err := send(t, "nextcloudtalk", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/ocs/v2.php/apps/spreed/api/v1/bot/abcd1234/message" || c.headers.Get("OCS-APIRequest") != "true" {
		t.Errorf("yol/başlık yanlış: %s", c.path)
	}
	var body map[string]string
	json.Unmarshal([]byte(c.body), &body)
	random := c.headers.Get("X-Nextcloud-Talk-Bot-Random")
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(random + body["message"]))
	if len(random) != 64 || c.headers.Get("X-Nextcloud-Talk-Bot-Signature") != hex.EncodeToString(m.Sum(nil)) {
		t.Errorf("imza yanlış")
	}
	if !strings.Contains(body["message"], "ha.example.com") || len(body["referenceId"]) != 64 {
		t.Errorf("gövde yanlış: %v", body)
	}
}

func TestNextcloudIncidentioRejects(t *testing.T) {
	bad := map[string]string{
		"incidentio":    `{"source_id":"","token":"x"}`,
		"nextcloudtalk": `{"server_url":"https://bulut.example.com","room":"ab/cd","secret":"` + strings.Repeat("s", 40) + `"}`,
	}
	for typ, raw := range bad {
		p, _ := Get(typ)
		if _, err := p.Normalize(json.RawMessage(raw)); err == nil {
			t.Errorf("%s: hata bekleniyordu", typ)
		}
	}
	p, _ := Get("incidentio")
	if _, err := p.Normalize(json.RawMessage(`{"source_id":"01AB","token":""}`)); err == nil {
		t.Error("boş belirteç kabul edildi")
	}
	p, _ = Get("nextcloudtalk")
	if _, err := p.Normalize(json.RawMessage(`{"server_url":"https://b.example.com","room":"abcd1234","secret":"kisa"}`)); err == nil {
		t.Error("kısa sır kabul edildi")
	}
}
