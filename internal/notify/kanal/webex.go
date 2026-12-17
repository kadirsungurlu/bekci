package kanal

import (
	"context"
	"encoding/json"
	"strings"
	"unicode/utf8"
)

// Test edilebilirlik için değiştirilebilir; gerçek adres Webex mesaj API'si.
var webexAPI = "https://webexapis.com/v1/messages"

// Webex markdown alanı en çok 7439 bayt kabul eder.
const webexMaxMarkdown = 7000

func init() { Register("webex", webex{}) }

type webexConfig struct {
	BotToken string `json:"bot_token"`
	RoomID   string `json:"room_id"`
}

type webex struct{}

func (webex) Secrets() []string { return []string{"bot_token"} }

func (webex) Normalize(raw json.RawMessage) (json.RawMessage, error) {
	var c webexConfig
	if err := decode(raw, &c); err != nil {
		return nil, err
	}
	c.BotToken = strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(c.BotToken), "Bearer "))
	c.RoomID = strings.TrimSpace(c.RoomID)
	if err := required("Bot token", c.BotToken); err != nil {
		return nil, err
	}
	if err := required("Oda kimliği", c.RoomID); err != nil {
		return nil, err
	}
	if strings.ContainsAny(c.BotToken, " \r\n") {
		return nil, invalid("Bot token geçersiz")
	}
	if strings.ContainsAny(c.RoomID, " /?#") || len(c.RoomID) > 200 {
		return nil, invalid("Oda kimliği geçersiz")
	}
	return encode(c), nil
}

func (webex) Send(ctx context.Context, raw json.RawMessage, ev Event) error {
	var c webexConfig
	json.Unmarshal(raw, &c)
	md := "**" + ev.Title() + "**\n\n" + ev.Body()
	if u := ev.DetailURL(); u != "" {
		md += "\n\n" + u
	}
	if len(md) > webexMaxMarkdown {
		md = md[:webexMaxMarkdown]
		for !utf8.ValidString(md) {
			md = md[:len(md)-1]
		}
		md += "…"
	}
	return postJSON(ctx, webexAPI, map[string]any{"roomId": c.RoomID, "markdown": md},
		map[string]string{"Authorization": "Bearer " + c.BotToken})
}
