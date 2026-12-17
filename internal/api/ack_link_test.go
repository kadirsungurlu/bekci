package api

import (
	"context"
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"
)

func TestAckLinkFlow(t *testing.T) {
	admin, srv := setupAdminSrv(t)
	ctx := context.Background()
	m := admin.push("E-posta onay")
	now := srv.now().Unix()
	if err := srv.store.OpenIncident(ctx, m.ID, now-60, "HTTP 503"); err != nil {
		t.Fatal(err)
	}
	id, _ := srv.store.OpenIncidentID(ctx, m.ID)
	anon := &http.Client{} // oturumsuz
	do := func(method, tok, action string) (int, string) {
		var resp *http.Response
		var err error
		if method == "GET" {
			resp, err = anon.Get(admin.srv.URL + "/onay/" + tok)
		} else {
			resp, err = anon.PostForm(admin.srv.URL+"/onay/"+tok, url.Values{"action": {action}})
		}
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		return resp.StatusCode, string(b)
	}

	tok, err := srv.store.CreateAckLink(ctx, id, "Ops", now, now+3600)
	if err != nil {
		t.Fatal(err)
	}
	// GET yalnız formu gösterir, olayı değiştirmez (e-posta tarayıcısı önceden açabilir).
	if code, body := do("GET", tok, ""); code != 200 || !strings.Contains(body, `value="ack"`) {
		t.Fatalf("GET %d %s", code, body)
	}
	if inc, _ := srv.store.GetIncident(ctx, id); inc.AckedAt != 0 {
		t.Fatal("GET olayı onayladı")
	}
	// X-Uptime başlığı olmadan form POST'u çalışır (belirteç sırdır).
	if code, body := do("POST", tok, "ack"); code != 200 || !strings.Contains(body, "Olay onaylandı") {
		t.Fatalf("POST %d %s", code, body)
	}
	inc, _ := srv.store.GetIncident(ctx, id)
	if inc.AckedAt == 0 || inc.AckedBy != "E-posta (Ops)" {
		t.Fatalf("onay yok: %+v", inc)
	}
	// Tek kullanımlık.
	if code, _ := do("POST", tok, "snooze"); code != http.StatusConflict {
		t.Fatalf("ikinci kullanım %d", code)
	}
	if code, body := do("GET", tok, ""); code != 200 || !strings.Contains(body, "kullanıldı") || strings.Contains(body, `value="ack"`) {
		t.Fatalf("kullanılmış GET %d %s", code, body)
	}
	// İşlem kaydı.
	entries, _ := srv.store.ListAudit(ctx, 0, 20)
	found := false
	for _, a := range entries {
		found = found || (a.Action == "incident.ack" && strings.Contains(a.Detail, "E-posta bağlantısı: Ops"))
	}
	if !found {
		t.Fatalf("işlem kaydı yok: %+v", entries)
	}

	// Erteleme.
	// Erteleme Slack düğmesinden (ÜRÜN-37a): kaynak "Slack bağlantısı".
	tok2, _ := srv.store.CreateAckLinkVia(ctx, id, "slack", "Ekip", now, now+3600)
	if code, body := do("POST", tok2, "snooze"); code != 200 || !strings.Contains(body, "ertelendi") {
		t.Fatalf("snooze %d %s", code, body)
	}
	slackAudit := false
	entries, _ = srv.store.ListAudit(ctx, 0, 20)
	for _, a := range entries {
		slackAudit = slackAudit || (a.Action == "incident.snooze" && strings.Contains(a.Detail, "Slack bağlantısı: Ekip") && a.Username == "slack")
	}
	if !slackAudit {
		t.Fatalf("Slack işlem kaydı yok: %+v", entries)
	}
	if inc, _ := srv.store.GetIncident(ctx, id); inc.SnoozedUntil <= now {
		t.Fatalf("erteleme yok: %+v", inc)
	}

	// Geçersiz ve süresi dolmuş belirteç.
	if code, _ := do("GET", "yok", ""); code != 404 {
		t.Fatalf("geçersiz %d", code)
	}
	old, _ := srv.store.CreateAckLink(ctx, id, "Ops", now-7200, now-3600)
	if code, _ := do("POST", old, "ack"); code != 404 {
		t.Fatalf("süresi dolmuş %d", code)
	}
}
