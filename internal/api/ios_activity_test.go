package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"testing"

	"github.com/kadirsungurlu/bekci/apns"
	"github.com/kadirsungurlu/bekci/internal/store"
)

type activityTestPayload struct {
	Aps struct {
		Event     string          `json:"event"`
		State     activityState   `json:"content-state"`
		AttrsType string          `json:"attributes-type"`
		Attrs     activityAttrs   `json:"attributes"`
		Alert     json.RawMessage `json:"alert"`
		Dismissal int64           `json:"dismissal-date"`
		Timestamp int64           `json:"timestamp"`
	} `json:"aps"`
}

func activityReqs(f *fakeRelay) []activityTestPayload {
	var out []activityTestPayload
	for _, r := range f.all() {
		if r.PushType != apns.PushTypeLiveActivity {
			continue
		}
		var p activityTestPayload
		json.Unmarshal(r.Payload, &p)
		out = append(out, p)
	}
	return out
}

func TestIOSLiveActivity(t *testing.T) {
	t.Setenv("APNS_KEY_FILE", "")
	relay := newFakeRelay(t)
	t.Setenv("RELAY_URL", relay.srv.URL)
	admin := setupAdmin(t)
	tok := mobileTokenFor(t, admin, "tr")
	alertTok, startTok, actTok := fmt.Sprintf("%064x", 1), fmt.Sprintf("%064x", 2), fmt.Sprintf("%064x", 3)

	var info struct {
		Features map[string]bool `json:"features"`
	}
	admin.mustDo("GET", "/api/mobile/info", nil, &info, 200)
	if !info.Features["live_activity"] {
		t.Fatalf("live_activity özelliği yok: %+v", info.Features)
	}
	if st, b := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": alertTok, "env": "sandbox"}); st != 200 {
		t.Fatalf("push kaydı: %d %s", st, b)
	}
	if st, _ := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": startTok, "env": "sandbox", "type": "nope"}); st != 400 {
		t.Fatalf("bilinmeyen tür: %d", st)
	}
	if st, _ := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": actTok, "env": "sandbox", "type": "activity"}); st != 400 {
		t.Fatalf("incident_id'siz etkinlik: %d", st)
	}
	if st, b := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": startTok, "env": "sandbox", "type": "activity_start"}); st != 200 {
		t.Fatalf("başlatma belirteci: %d %s", st, b)
	}

	// Kesinti: bildirim + uzaktan başlatma.
	m := admin.push("Ödeme API")
	admin.mustDo("POST", "/api/notifications", map[string]any{"name": "iPhone", "type": "ios", "config": map[string]any{"users": ""}, "apply_existing": true}, nil, 201)
	admin.mustDo("GET", "/api/push/"+m.PushToken+"?status=down&msg=x", nil, nil, 200)
	waitFor(t, "etkinlik başlatıldı", func() bool { return len(activityReqs(relay)) >= 1 })
	start := activityReqs(relay)[0]
	if start.Aps.Event != "start" || start.Aps.AttrsType != iosActivityAttributesType || start.Aps.Attrs.Title != "Ödeme API" ||
		start.Aps.Attrs.IncidentID == 0 || start.Aps.State.Status != "open" || start.Aps.State.Started == 0 || len(start.Aps.Alert) == 0 {
		t.Fatalf("başlatma yükü: %+v", start.Aps)
	}
	for _, r := range relay.all() {
		if r.PushType == apns.PushTypeLiveActivity && r.Token != startTok {
			t.Fatalf("başlatma yanlış belirtece: %+v", r)
		}
	}
	incID := start.Aps.Attrs.IncidentID

	// Cihaz güncelleme belirtecini kaydeder; onay -> update (acked).
	if st, _ := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": actTok, "env": "sandbox", "type": "activity", "incident_id": 999999}); st != 404 {
		t.Fatalf("olmayan olay: %d", st)
	}
	if st, b := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": actTok, "env": "sandbox", "type": "activity", "incident_id": incID}); st != 200 {
		t.Fatalf("etkinlik belirteci: %d %s", st, b)
	}
	if st, b := admin.mobile("POST", fmt.Sprintf("/api/incidents/%d/ack", incID), tok, map[string]string{"note": ""}); st != 200 {
		t.Fatalf("onay: %d %s", st, b)
	}
	waitFor(t, "etkinlik güncellendi", func() bool { return len(activityReqs(relay)) >= 2 })
	upd := activityReqs(relay)[1]
	if upd.Aps.Event != "update" || upd.Aps.State.Status != "acked" || upd.Aps.State.By != "kadir" {
		t.Fatalf("güncelleme yükü: %+v", upd.Aps)
	}

	// Düzelme -> end, kayıt silinir.
	admin.mustDo("GET", "/api/push/"+m.PushToken+"?status=up", nil, nil, 200)
	waitFor(t, "etkinlik bitti", func() bool {
		for _, p := range activityReqs(relay) {
			if p.Aps.Event == "end" {
				return true
			}
		}
		return false
	})
	for _, p := range activityReqs(relay) {
		if p.Aps.Event == "end" && (p.Aps.State.Status != "resolved" || p.Aps.State.Ended == 0 || p.Aps.Dismissal <= p.Aps.Timestamp) {
			t.Fatalf("bitiş yükü: %+v", p.Aps)
		}
	}
	if st, _ := admin.mobile("POST", "/api/mobile/push", tok, map[string]any{"token": actTok, "env": "sandbox", "type": "activity", "incident_id": incID}); st != http.StatusConflict {
		t.Fatalf("kapanmış olaya etkinlik: %d", st)
	}

	// Silme uçları.
	if st, _ := admin.mobile("DELETE", "/api/mobile/push?type=activity_start", tok, nil); st != 200 {
		t.Fatalf("başlatma belirteci silme: %d", st)
	}
	var devs []store.MobileDevice
	admin.mustDo("GET", "/api/mobile/devices", nil, &devs, 200)
	if len(devs) != 1 || !devs[0].Push {
		t.Fatalf("bildirim belirteci etkilenmemeli: %+v", devs)
	}
}
