package api

import (
	"context"
	"io"
	"net/http"
	"strings"
	"testing"
)

// BASE_URL yokken abonelik bağlantıları istekteki yabancı Host başlığından
// değil, panelin yönetici oturumlarından bildiği adresten kurulur.
func TestSubscribeLinkBaseIgnoresHost(t *testing.T) {
	se := setupSubs(t, 0)
	se.s.BaseURL = ""
	panel := se.srv.URL
	se.mustDo("GET", "/api/settings", nil, nil, 200) // yönetici oturumu: adres öğrenilir
	se.enableMail()
	se.setSubscriptions(true, 200)

	anon := &http.Client{}
	if c := hostReq(t, anon, "POST", panel+"/api/public/pages/durum/subscribe", "kotu.example", map[string]string{"email": "a@ornek.com", "lang": "tr"}); c != 202 {
		t.Fatalf("subscribe: %d", c)
	}
	m := se.waitMails("a@ornek.com", 1)[0]
	if strings.Contains(m.text, "kotu.example") || !strings.Contains(m.text, panel+"/durum/durum?abonelik=onay") {
		t.Fatalf("onay bağlantısı panel adresinde değil: %q", m.text)
	}
	sub, err := se.s.store.PageSubscriberByEmail(context.Background(), se.pageID, "a@ornek.com")
	if err != nil || sub.BaseURL != panel {
		t.Fatalf("kayıtlı taban %q (hata %v), beklenen %q", sub.BaseURL, err, panel)
	}

	// Eski kayıtta yabancı taban: gönderimde panel adresine düşer.
	if b, ok := se.s.knownBase(context.Background(), "http://kotu.example"); !ok || b != panel {
		t.Fatalf("knownBase yabancı: %q %v", b, ok)
	}
	if b, _ := se.s.knownBase(context.Background(), panel+"/"); b != panel {
		t.Fatalf("knownBase bilinen: %q", b)
	}

	// Akış: yabancı Host bağlantılara girmez.
	req, _ := http.NewRequest("GET", panel+"/api/public/pages/durum/feed.xml", nil)
	req.Host = "kotu.example"
	resp, err := anon.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()
	if resp.StatusCode != 200 || strings.Contains(string(body), "kotu.example") || !strings.Contains(string(body), panel+"/durum/durum") {
		t.Fatalf("akış %d: %s", resp.StatusCode, body)
	}
}
