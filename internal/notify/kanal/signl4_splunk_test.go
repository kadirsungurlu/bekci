package kanal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestSplunkOnCall(t *testing.T) {
	c, srv := newCapture(t)
	cfg := map[string]any{"url": srv.URL + "/integrations/generic/20131114/alert/apikey/$routing_key", "routing_key": "ops"}
	if err := send(t, "splunkoncall", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/integrations/generic/20131114/alert/apikey/ops" {
		t.Errorf("yol yanlış: %s", c.path)
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	if body["message_type"] != "CRITICAL" || body["entity_id"] != "uptime-monitor-3" || body["state_start_time"] == nil {
		t.Errorf("gövde yanlış: %v", body)
	}

	certEv := downEvent
	certEv.Kind, certEv.CertDays = KindCert, 5
	if err := send(t, "splunkoncall", cfg, certEv); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["message_type"] != "WARNING" || body["entity_id"] != "uptime-monitor-3-cert" {
		t.Errorf("sertifika gövdesi yanlış: %v", body)
	}

	if err := send(t, "splunkoncall", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["message_type"] != "RECOVERY" || body["entity_id"] != "uptime-monitor-3" {
		t.Errorf("düzelme gövdesi yanlış: %v", body)
	}

	p, _ := Get("splunkoncall")
	out, err := p.Normalize(json.RawMessage(`{"url":" https://alert.victorops.com/integrations/generic/20131114/alert/k/ ","routing_key":"r"}`))
	if err != nil || !strings.Contains(string(out), `"url":"https://alert.victorops.com/integrations/generic/20131114/alert/k"`) || !strings.Contains(string(out), `"level":"critical"`) {
		t.Errorf("normalize: %s %v", out, err)
	}
}

func TestSignl4(t *testing.T) {
	c, srv := newCapture(t)
	old := signl4API
	signl4API = srv.URL + "/webhook/"
	defer func() { signl4API = old }()

	cfg := map[string]any{"team_secret": "https://connect.signl4.com/webhook/abc123", "service": "Web"}
	if err := send(t, "signl4", cfg, downEvent); err != nil {
		t.Fatal(err)
	}
	if c.path != "/webhook/abc123" {
		t.Errorf("yol yanlış: %s", c.path)
	}
	var body map[string]any
	json.Unmarshal([]byte(c.body), &body)
	if body["X-S4-Status"] != "new" || body["X-S4-ExternalID"] != "uptime-monitor-3" || body["X-S4-Service"] != "Web" {
		t.Errorf("gövde yanlış: %v", body)
	}
	if err := send(t, "signl4", cfg, upEvent); err != nil {
		t.Fatal(err)
	}
	json.Unmarshal([]byte(c.body), &body)
	if body["X-S4-Status"] != "resolved" || body["X-S4-ExternalID"] != "uptime-monitor-3" {
		t.Errorf("düzelme gövdesi yanlış: %v", body)
	}
}

func TestSignl4SplunkNormalizeRejects(t *testing.T) {
	bad := map[string]string{
		"splunkoncall": `{"url":"ftp://x","routing_key":"r"}`,
		"signl4":       `{"team_secret":""}`,
	}
	more := []struct{ typ, cfg string }{
		{"splunkoncall", `{"url":"https://a/b","routing_key":""}`},
		{"splunkoncall", `{"url":"https://a/b","routing_key":"a/b"}`},
		{"splunkoncall", `{"url":"https://a/b","routing_key":"r","level":"fatal"}`},
		{"signl4", `{"team_secret":"a b"}`},
	}
	for typ, cfg := range bad {
		more = append(more, struct{ typ, cfg string }{typ, cfg})
	}
	for _, m := range more {
		p, ok := Get(m.typ)
		if !ok {
			t.Fatalf("%s: kayıtlı değil", m.typ)
		}
		if _, err := p.Normalize(json.RawMessage(m.cfg)); err == nil {
			t.Errorf("%s %s: reddedilmeliydi", m.typ, m.cfg)
		}
	}
}
