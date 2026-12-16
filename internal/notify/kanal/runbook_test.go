package kanal

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// ÜRÜN-58: açıklama ve runbook kesinti bildiriminin gövdesinde, düzelmede yok;
// webhook JSON'unda ve şablon yer tutucularında.
func TestRunbookInNotification(t *testing.T) {
	ev := Event{Kind: KindDown, MonitorName: "DB", Target: "db:5432", Message: "bağlantı reddedildi",
		Time: time.Unix(1_800_000_000, 0), Note: "Ana düğüm", Runbook: "https://wiki.ornek.com/db", Lang: "tr"}
	body := ev.Body()
	if !strings.Contains(body, "Açıklama: Ana düğüm") || !strings.Contains(body, "Runbook: https://wiki.ornek.com/db") {
		t.Fatalf("gövde:\n%s", body)
	}
	en := ev
	en.Lang = "en"
	if !strings.Contains(en.Body(), "Description: Ana düğüm") {
		t.Fatalf("en gövde:\n%s", en.Body())
	}
	up := ev
	up.Kind = KindUp
	if strings.Contains(up.Body(), "Runbook") {
		t.Fatalf("düzelmede runbook olmamalı:\n%s", up.Body())
	}
	if got := RenderWebhookTemplate(`{"r":"{{runbook}}","n":"{{note}}"}`, "application/json", ev); got != `{"r":"https://wiki.ornek.com/db","n":"Ana düğüm"}` {
		t.Fatalf("şablon: %s", got)
	}

	var p WebhookPayload
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		json.Unmarshal(b, &p)
	}))
	defer srv.Close()
	raw, _ := json.Marshal(map[string]string{"url": srv.URL})
	if err := (webhook{}).Send(t.Context(), raw, ev); err != nil {
		t.Fatal(err)
	}
	if p.Monitor.Note != "Ana düğüm" || p.Monitor.Runbook != "https://wiki.ornek.com/db" {
		t.Fatalf("webhook: %+v", p.Monitor)
	}
}
