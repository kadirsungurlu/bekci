package kanal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestTelegramKeyboard(t *testing.T) {
	on := telegramConfig{BotToken: "x", ChatID: "1", Interactive: true}
	kb := telegramKeyboard(on, Event{Kind: KindDown, IncidentID: 42})
	b, _ := json.Marshal(kb)
	if !strings.Contains(string(b), `"callback_data":"bk:a:42"`) || !strings.Contains(string(b), `"callback_data":"bk:s:42"`) ||
		!strings.Contains(string(b), "Onayla") {
		t.Fatalf("düğmeler: %s", b)
	}
	if b, _ := json.Marshal(telegramKeyboard(on, Event{Kind: KindDown, IncidentID: 42, Lang: "en"})); !strings.Contains(string(b), "Acknowledge") {
		t.Fatalf("en: %s", b)
	}
	for name, c := range map[string]struct {
		c  telegramConfig
		ev Event
	}{
		"kapalı":    {telegramConfig{BotToken: "x"}, Event{Kind: KindDown, IncidentID: 42}},
		"olaysız":   {on, Event{Kind: KindDown}},
		"düzelme":   {on, Event{Kind: KindUp, IncidentID: 42}},
		"onaylandı": {on, Event{Kind: KindAcked, IncidentID: 42}},
	} {
		if kb := telegramKeyboard(c.c, c.ev); kb != nil {
			t.Errorf("%s: düğme olmamalı: %v", name, kb)
		}
	}
	if tok, ok := TelegramInteractive(json.RawMessage(`{"bot_token":"t","interactive":true}`)); !ok || tok != "t" {
		t.Fatal("TelegramInteractive")
	}
	if _, ok := TelegramInteractive(json.RawMessage(`{"bot_token":"t"}`)); ok {
		t.Fatal("kapalıyken açık")
	}
}
