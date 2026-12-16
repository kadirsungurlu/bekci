package api

import (
	"fmt"
	"testing"
)

func TestParseSubscriberCSV(t *testing.T) {
	in := "\xef\xbb\xbfAd;E-posta\nAyşe;Ayse@Ornek.com\nBob; bob@ornek.com \nX;yanlis\nY;ayse@ornek.com\n"
	got, bad, err := parseSubscriberCSV(in)
	if err != nil || len(got) != 2 || got[0] != "ayse@ornek.com" || got[1] != "bob@ornek.com" || len(bad) != 1 {
		t.Fatalf("got %v bad %v err %v", got, bad, err)
	}
	// Başlıksız: ilk sütun.
	got, _, _ = parseSubscriberCSV("a@ornek.com,x\nb@ornek.com\n")
	if len(got) != 2 {
		t.Fatalf("başlıksız: %v", got)
	}
}

func TestImportSubscribers(t *testing.T) {
	se := setupSubs(t, 1000)
	path := fmt.Sprintf("/api/status-pages/%d/subscribers/import", se.pageID)
	csv := "email\na@ornek.com\nb@ornek.com\nbozuk\n"
	// Abonelik kapalıyken 409.
	se.mustDo("POST", path, map[string]any{"csv": csv}, nil, 409)
	se.enableMail()
	se.setSubscriptions(true, 200)
	se.subscribe("a@ornek.com", 202) // var olan atlanır
	se.waitMails("a@ornek.com", 1)

	var res subImportResult
	se.mustDo("POST", path, map[string]any{"csv": csv}, &res, 200)
	if res.Added != 1 || res.Existing != 1 || len(res.Invalid) != 1 || res.Mailed != 1 || res.Mode != "confirm" {
		t.Fatalf("sonuç: %+v", res)
	}
	m := se.waitMails("b@ornek.com", 1)
	tok := se.confirmToken(m[0])
	se.anon().mustDo("POST", "/api/public/subscriptions/confirm", map[string]string{"token": tok}, nil, 200)
	se.quiet("a@ornek.com", 1) // var olana yeni posta gitmez

	// Onaylı kip: e-posta yok, abone hemen onaylı.
	se.mustDo("POST", path, map[string]any{"csv": "c@ornek.com", "mode": "consented"}, &res, 200)
	if res.Added != 1 || res.Mailed != 0 {
		t.Fatalf("onaylı: %+v", res)
	}
	se.quiet("c@ornek.com", 0)
	var list struct {
		Count, Pending int
	}
	se.mustDo("GET", fmt.Sprintf("/api/status-pages/%d/subscribers", se.pageID), nil, &list, 200)
	if list.Count != 2 || list.Pending != 1 {
		t.Fatalf("liste: %+v", list)
	}
	se.mustDo("POST", path, map[string]any{"csv": "d@ornek.com", "mode": "x"}, nil, 400)
	se.mustDo("POST", path, map[string]any{"csv": "bozuk"}, nil, 400)

	// Editör onaylı kip seçemez.
	ed, _ := se.newUser("editor1", "editor", nil)
	ed.mustDo("POST", path, map[string]any{"csv": "e@ornek.com", "mode": "consented"}, nil, 403)
	ed.mustDo("POST", path, map[string]any{"csv": "e@ornek.com"}, nil, 200)
}
