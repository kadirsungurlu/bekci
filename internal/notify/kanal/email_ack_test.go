package kanal

import (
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
