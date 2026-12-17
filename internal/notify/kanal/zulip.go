package kanal

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net/mail"
	"net/url"
	"strings"
	"unicode/utf8"

	"github.com/kadirsungurlu/bekci/internal/brand"
)

func init() { Register("zulip", zulip{}) }

// Zulip: bot e-postası + API anahtarıyla (Basic) /api/v1/messages, kanal (stream) + konu.
type zulipConfig struct {
	URL      string `json:"url"`
	BotEmail string `json:"bot_email"`
	APIKey   string `json:"api_key"`
	Stream   string `json:"stream"`
	Topic    string `json:"topic,omitempty"`
}

type zulip struct{}

func (zulip) Secrets() []string { return []string{"api_key"} }

func (zulip) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c zulipConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.URL = strings.TrimRight(strings.TrimSpace(c.URL), "/")
	c.BotEmail = strings.TrimSpace(c.BotEmail)
	c.APIKey = strings.TrimSpace(c.APIKey)
	c.Stream = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.Stream), "#"))
	c.Topic = strings.TrimSpace(c.Topic)
	if err := validURL("Zulip adresi", c.URL); err != nil {
		return nil, err
	}
	if u, _ := url.Parse(c.URL); u != nil && (u.RawQuery != "" || u.Fragment != "") {
		return nil, invalid("Zulip adresi sorgu içermemeli")
	}
	if err := required("Bot e-postası", c.BotEmail); err != nil {
		return nil, err
	}
	if _, err := mail.ParseAddress(c.BotEmail); err != nil || strings.Contains(c.BotEmail, " ") {
		return nil, invalid("Bot e-postası geçersiz")
	}
	if err := required("API anahtarı", c.APIKey); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.APIKey, " \r\n:") {
		return nil, invalid("API anahtarı geçersiz")
	}
	if err := required("Kanal (stream)", c.Stream); err != nil {
		return nil, err
	}
	if utf8.RuneCountInString(c.Stream) > 60 || utf8.RuneCountInString(c.Topic) > 60 {
		return nil, invalid("Kanal ve konu en çok 60 karakter olabilir")
	}
	return encode(c), nil
}

func (zulip) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c zulipConfig
	json.Unmarshal(raw, &c)
	topic := c.Topic
	if topic == "" {
		topic = ev.MonitorName
		if topic == "" {
			topic = brand.Name
		}
		if r := []rune(topic); len(r) > 60 {
			topic = string(r[:59]) + "…"
		}
	}
	content := robotMarkdown(ev)
	if r := []rune(content); len(r) > 9900 {
		content = string(r[:9900]) + "…"
	}
	form := url.Values{"type": {"stream"}, "to": {c.Stream}, "topic": {topic}, "content": {content}}
	auth := base64.StdEncoding.EncodeToString([]byte(c.BotEmail + ":" + c.APIKey))
	return doRequest(ctx, "POST", c.URL+"/api/v1/messages", strings.NewReader(form.Encode()), map[string]string{
		"Content-Type":  "application/x-www-form-urlencoded",
		"Authorization": "Basic " + auth,
	})
}
