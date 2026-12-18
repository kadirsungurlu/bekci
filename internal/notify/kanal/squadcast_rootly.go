package kanal

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

func init() {
	Register("squadcast", squadcast{})
	Register("rootly", rootly{})
}

// Squadcast: hizmetin "Incident Webhook" uyarı kaynağı adresi
// (https://api.squadcast.com/v2/incidents/api/<anahtar>, AB bölgesinde api.eu.squadcast.com).
// Aynı event_id ile status=resolve olayı kapatır.
type squadcastConfig struct {
	WebhookURL string `json:"webhook_url"`
}

type squadcast struct{}

// Adresin sonundaki anahtar olay açmaya yeter: gizli tutulur.
func (squadcast) Secrets() []string { return []string{"webhook_url"} }

func (squadcast) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c squadcastConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.WebhookURL = strings.TrimSpace(c.WebhookURL)
	if err := required("Webhook adresi", c.WebhookURL); err != nil {
		return nil, err
	}
	if err := validURL("Webhook adresi", c.WebhookURL); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (squadcast) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c squadcastConfig
	json.Unmarshal(raw, &c)
	status := "trigger"
	if ev.IsRecovery() {
		status = "resolve"
	}
	tags := map[string]string{"source": brand.Name, "kind": string(ev.Kind)}
	if ev.MonitorName != "" {
		tags["monitor"] = ev.MonitorName
	}
	if ev.Target != "" {
		tags["target"] = ev.Target
	}
	desc := ev.Body()
	if u := ev.DetailURL(); u != "" {
		desc += "\n\n" + u
	}
	return postJSON(ctx, c.WebhookURL, map[string]any{
		"message":     ev.Title(),
		"description": desc,
		"status":      status,
		"event_id":    ev.AlertKey(),
		"tags":        tags,
	}, nil)
}

// Rootly: "Generic Webhook" uyarı kaynağı. Belirteç Bearer olarak gider; Rootly
// tarafında alan eşlemesi title/description, otomatik çözme için external_id +
// status (resolved) seçilir.
var rootlyAPI = "https://webhooks.rootly.com/webhooks/incoming/generic_webhooks"

type rootlyConfig struct {
	URL   string `json:"url"`
	Token string `json:"token"`
}

type rootly struct{}

func (rootly) Secrets() []string { return []string{"token"} }

func (rootly) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c rootlyConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimSpace(c.URL)
	if c.URL != "" {
		if err := validURL("Webhook adresi", c.URL); err != nil {
			return nil, err
		}
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if err := required("Belirteç", c.Token); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (rootly) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c rootlyConfig
	json.Unmarshal(raw, &c)
	addr := c.URL
	if addr == "" {
		addr = rootlyAPI
	}
	status := "firing"
	if ev.IsRecovery() {
		status = "resolved"
	}
	payload := map[string]any{
		"title":       ev.Title(),
		"description": ev.Body(),
		"status":      status,
		"external_id": ev.AlertKey(),
		"source":      brand.Name,
		"kind":        string(ev.Kind),
	}
	if ev.MonitorName != "" {
		payload["monitor"] = ev.MonitorName
	}
	if ev.Target != "" {
		payload["target"] = ev.Target
	}
	if u := ev.DetailURL(); u != "" {
		payload["url"] = u
	}
	return postJSON(ctx, addr, payload, map[string]string{"Authorization": "Bearer " + c.Token})
}
