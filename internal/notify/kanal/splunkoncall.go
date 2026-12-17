package kanal

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

// Splunk On-Call (eski VictorOps) REST uç noktası:
// https://alert.victorops.com/integrations/generic/20131114/alert/<api_key>/<routing_key>
// Kullanıcı entegrasyon sayfasındaki adresi olduğu gibi yapıştırır ("/$routing_key"
// sonekiyle ya da soneksiz); yönlendirme anahtarı ayrı alandır.
func init() { Register("splunkoncall", splunkOnCall{}) }

type splunkOnCallConfig struct {
	URL        string `json:"url"`
	RoutingKey string `json:"routing_key"`
	Level      string `json:"level"` // critical | warning | info
}

type splunkOnCall struct{}

func (splunkOnCall) Secrets() []string { return []string{"url"} }

// splunkBase uç adresinden "/$routing_key" yer tutucusunu ve sondaki eğik çizgiyi atar.
func splunkBase(u string) string {
	u = strings.TrimSpace(u)
	u = strings.TrimSuffix(u, "/")
	if i := strings.LastIndex(u, "/"); i >= 0 && strings.HasPrefix(u[i+1:], "$") {
		u = u[:i]
	}
	return strings.TrimSuffix(u, "/")
}

func (splunkOnCall) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c splunkOnCallConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = splunkBase(c.URL)
	if err := required("REST uç adresi", c.URL); err != nil {
		return nil, err
	}
	if err := validURL("REST uç adresi", c.URL); err != nil {
		return nil, err
	}
	c.RoutingKey = strings.TrimSpace(c.RoutingKey)
	if err := required("Yönlendirme anahtarı", c.RoutingKey); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.RoutingKey, "/?# ") {
		return nil, invalid("Yönlendirme anahtarı geçersiz")
	}
	c.Level = strings.ToLower(strings.TrimSpace(c.Level))
	if c.Level == "" {
		c.Level = "critical"
	}
	switch c.Level {
	case "critical", "warning", "info":
	default:
		return nil, invalid("Düzey critical, warning veya info olmalı")
	}
	return encode(c), nil
}

func (splunkOnCall) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c splunkOnCallConfig
	json.Unmarshal(raw, &c)
	msgType := strings.ToUpper(c.Level)
	switch {
	case ev.IsRecovery():
		msgType = "RECOVERY"
	case ev.Kind == KindCert || ev.Kind == KindLocationDown || ev.Kind == KindContentChange || (ev.Kind == KindDomain && !ev.DomainIsCritical()) || ev.IsWarning():
		if msgType == "CRITICAL" {
			msgType = "WARNING"
		}
	}
	payload := map[string]any{
		"message_type":        msgType,
		"entity_id":           ev.AlertKey(),
		"entity_display_name": ev.Title(),
		"state_message":       ev.Body(),
		"state_start_time":    ev.Time.Unix(),
		"monitoring_tool":     brand.Name,
	}
	if ev.Target != "" {
		payload["target"] = ev.Target
	}
	if u := ev.DetailURL(); u != "" {
		payload["alert_url"] = u
	}
	return postJSON(ctx, splunkBase(c.URL)+"/"+url.PathEscape(c.RoutingKey), payload, nil)
}
