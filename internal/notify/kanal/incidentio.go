package kanal

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

// Test edilebilirlik için değiştirilebilir; gerçek adres incident.io Alert Events HTTP API.
var incidentioAPI = "https://api.incident.io/v2/alert_events/http/"

func init() { Register("incidentio", incidentio{}) }

type incidentioConfig struct {
	SourceID string `json:"source_id"`
	Token    string `json:"token"`
}

type incidentio struct{}

func (incidentio) Secrets() []string { return []string{"token"} }

func (incidentio) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c incidentioConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.SourceID = strings.TrimSpace(c.SourceID)
	// Tam adres yapıştırılırsa son parça uyarı kaynağı kimliğidir.
	if strings.HasPrefix(c.SourceID, "http://") || strings.HasPrefix(c.SourceID, "https://") {
		u, err := url.Parse(c.SourceID)
		if err != nil {
			return nil, invalid("Uyarı kaynağı kimliği geçersiz")
		}
		p := strings.Trim(u.Path, "/")
		c.SourceID = p[strings.LastIndex(p, "/")+1:]
	}
	if err := required("Uyarı kaynağı kimliği", c.SourceID); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.SourceID, "/?# ") || len(c.SourceID) > 100 {
		return nil, invalid("Uyarı kaynağı kimliği geçersiz")
	}
	c.Token = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Token), "Bearer "))
	if err := required("Belirteç", c.Token); err != nil {
		return nil, err
	}
	return encode(c), nil
}

func (incidentio) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c incidentioConfig
	json.Unmarshal(raw, &c)
	status := "firing"
	if ev.IsRecovery() {
		status = "resolved"
	}
	meta := map[string]any{"source": brand.Name, "kind": string(ev.Kind)}
	if ev.Target != "" {
		meta["target"] = ev.Target
	}
	if ev.MonitorName != "" {
		meta["monitor"] = ev.MonitorName
	}
	payload := map[string]any{
		"title":             ev.Title(),
		"description":       ev.Body(),
		"deduplication_key": ev.AlertKey(),
		"status":            status,
		"metadata":          meta,
	}
	if u := ev.DetailURL(); u != "" {
		payload["source_url"] = u
	}
	return postJSON(ctx, incidentioAPI+url.PathEscape(c.SourceID), payload,
		map[string]string{"Authorization": "Bearer " + c.Token})
}
