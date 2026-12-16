package kanal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestWebhookBodyTemplate(t *testing.T) {
	c, srv := newCapture(t)
	ev := downEvent
	ev.MonitorName = `a "b" \ c`
	ev.IncidentID = 42
	tpl := `{"m":"{{monitor}}","s":"{{ status }}","id":{{raw:incident_id}},"msg":"{{message}}"}`
	if err := send(t, "webhook", map[string]any{"url": srv.URL + "/h", "body_template": tpl}, ev); err != nil {
		t.Fatal(err)
	}
	var got map[string]any
	if err := json.Unmarshal([]byte(c.body), &got); err != nil {
		t.Fatalf("gövde JSON değil: %v %s", err, c.body)
	}
	if got["m"] != ev.MonitorName || got["s"] != "down" || got["id"] != float64(42) {
		t.Errorf("gövde yanlış: %s", c.body)
	}
	if !strings.HasPrefix(c.headers.Get("Content-Type"), "application/json") {
		t.Errorf("içerik türü: %s", c.headers.Get("Content-Type"))
	}

	// Form: değerler URL kaçışlı, başlıktaki Content-Type ezilebilir.
	if err := send(t, "webhook", map[string]any{"url": srv.URL + "/f", "content_type": "application/x-www-form-urlencoded",
		"body_template": "text={{title}}&s={{status}}"}, ev); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(c.body, " ") || !strings.Contains(c.body, "&s=down") || !strings.HasPrefix(c.headers.Get("Content-Type"), "application/x-www-form-urlencoded") {
		t.Errorf("form gövdesi: %s %s", c.body, c.headers.Get("Content-Type"))
	}
}

func TestWebhookTemplateValidate(t *testing.T) {
	p, _ := Get("webhook")
	bad := []map[string]any{
		{"url": "https://x.example.com", "body_template": `{"a":"{{nope}}"}`},
		{"url": "https://x.example.com", "body_template": `{"a":{{monitor}}}`},
		{"url": "https://x.example.com", "body_template": `x`, "content_type": "text/html"},
		{"url": "https://x.example.com", "body_template": strings.Repeat("a", webhookTemplateMax+1), "content_type": "text/plain"},
	}
	for i, cfg := range bad {
		raw, _ := json.Marshal(cfg)
		if _, err := p.Normalize(raw); err == nil {
			t.Errorf("%d: hata beklenirdi", i)
		}
	}
	raw, _ := json.Marshal(map[string]any{"url": "https://x.example.com", "body_template": "  ", "content_type": "text/plain"})
	out, err := p.Normalize(raw)
	if err != nil || strings.Contains(string(out), "content_type") {
		t.Errorf("boş şablon temizlenmeli: %s %v", out, err)
	}
}
