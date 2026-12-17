package kanal

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestMailAckLink(t *testing.T) {
	ev := Event{Kind: KindDown, IncidentID: 7, MonitorName: "API", IncidentURL: "https://p.test/#/incidents/7",
		AckURL: "https://p.test/onay/abc"}
	if h := ev.HTML(); !strings.Contains(h, `href="https://p.test/onay/abc"`) || !strings.Contains(h, "Onayla / ertele") {
		t.Fatal("HTML'de onay bağlantısı yok")
	}
	if raw := string(buildMail("a@p.test", "b@p.test", ev)); !strings.Contains(raw, "onay/abc") {
		t.Fatal("iletide onay bağlantısı yok")
	}
	ev.AckURL = ""
	if strings.Contains(ev.HTML(), "/onay/") {
		t.Fatal("bağlantısız iletide onay düğmesi var")
	}
	if !EmailAckLinks([]byte(`{"ack_links":true}`)) || EmailAckLinks([]byte(`{}`)) {
		t.Fatal("EmailAckLinks")
	}
	if !AckLinkKinds(KindDown) || AckLinkKinds(KindUp) {
		t.Fatal("AckLinkKinds")
	}
}

// ÜRÜN-37a: Slack kanalında onay bağlantısı Block Kit url düğmesi olur.
func TestSlackAckButton(t *testing.T) {
	ev := Event{Kind: KindDown, IncidentID: 7, MonitorName: "API", AckURL: "https://p.test/onay/abc"}
	b, _ := json.Marshal(slackBody(ev))
	s := string(b)
	if !strings.Contains(s, `"url":"https://p.test/onay/abc"`) || !strings.Contains(s, `"type":"button"`) || !strings.Contains(s, `"text":"`) {
		t.Fatalf("düğme yok: %s", s)
	}
	ev.AckURL = ""
	if b, _ := json.Marshal(slackBody(ev)); strings.Contains(string(b), "blocks") {
		t.Fatal("bağlantısız iletide blok var")
	}
	out, err := slack{}.Normalize([]byte(`{"webhook_url":" https://hooks.slack.com/x ","ack_links":true}`))
	if err != nil || !EmailAckLinks(out) || strings.Contains(string(out), " https") {
		t.Fatalf("Normalize: %s %v", out, err)
	}
}
