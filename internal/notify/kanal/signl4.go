package kanal

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

// Test edilebilirlik için değiştirilebilir; gerçek adres SIGNL4 gelen webhook'u.
var signl4API = "https://connect.signl4.com/webhook/"

func init() { Register("signl4", signl4{}) }

type signl4Config struct {
	TeamSecret string `json:"team_secret"`
	Service    string `json:"service"`
}

type signl4 struct{}

func (signl4) Secrets() []string { return []string{"team_secret"} }

func (signl4) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c signl4Config
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.TeamSecret = strings.TrimSpace(c.TeamSecret)
	// Tam webhook adresi yapıştırılırsa son parça ekip anahtarıdır.
	if strings.HasPrefix(c.TeamSecret, "http://") || strings.HasPrefix(c.TeamSecret, "https://") {
		u, err := url.Parse(c.TeamSecret)
		if err != nil {
			return nil, invalid("Ekip anahtarı geçersiz")
		}
		p := strings.Trim(u.Path, "/")
		c.TeamSecret = p[strings.LastIndex(p, "/")+1:]
	}
	if err := required("Ekip anahtarı", c.TeamSecret); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.TeamSecret, "/?# ") {
		return nil, invalid("Ekip anahtarı geçersiz")
	}
	c.Service = strings.TrimSpace(c.Service)
	if len(c.Service) > 100 {
		return nil, invalid("Servis adı en çok 100 karakter olmalı")
	}
	return encode(c), nil
}

func (signl4) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c signl4Config
	json.Unmarshal(raw, &c)
	status := "new"
	if ev.IsRecovery() {
		status = "resolved"
	}
	payload := map[string]any{
		"Title":             ev.Title(),
		"Message":           ev.Body(),
		"X-S4-ExternalID":   ev.AlertKey(),
		"X-S4-Status":       status,
		"X-S4-SourceSystem": brand.Name,
	}
	if c.Service != "" {
		payload["X-S4-Service"] = c.Service
	}
	if ev.Target != "" {
		payload["Target"] = ev.Target
	}
	if u := ev.DetailURL(); u != "" {
		payload["Link"] = u
	}
	return postJSON(ctx, signl4API+url.PathEscape(c.TeamSecret), payload, nil)
}
