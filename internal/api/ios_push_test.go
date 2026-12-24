package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kadirsungurlu/bekci/apns"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// fakeRelay docs/PUSH-ROLE.md sözleşmesine uyan sahte röle.
type fakeRelay struct {
	srv  *httptest.Server
	mu   sync.Mutex
	reqs []apns.RelayRequest
	dead map[string]bool
}

func newFakeRelay(t *testing.T) *fakeRelay {
	f := &fakeRelay{dead: map[string]bool{}}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var in apns.RelayRequest
		if r.URL.Path != apns.RelayPath || json.NewDecoder(r.Body).Decode(&in) != nil || r.Header.Get("X-Bekci-Panel") != in.PanelID {
			w.WriteHeader(400)
			return
		}
		// Kimlik anahtardan türetilir; anahtarsız ya da başka kimlikle istek reddedilir.
		key := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		if len(key) < apns.RelayKeyMinLen || apns.RelayID(key) != in.PanelID {
			w.WriteHeader(401)
			w.Write([]byte(`{"reason":"BadRelayKey"}`))
			return
		}
		f.mu.Lock()
		f.reqs = append(f.reqs, in)
		dead := f.dead[in.Token]
		f.mu.Unlock()
		if dead {
			w.WriteHeader(http.StatusGone)
			w.Write([]byte(`{"reason":"Unregistered"}`))
			return
		}
		w.Write([]byte(`{"ok":true}`))
	}))
	t.Cleanup(f.srv.Close)
	return f
}

func (f *fakeRelay) all() []apns.RelayRequest {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]apns.RelayRequest(nil), f.reqs...)
}

type iosTestPayload struct {
	Aps struct {
		Alert    struct{ Title, Body string } `json:"alert"`
		Category string                       `json:"category"`
		ThreadID string                       `json:"thread-id"`
		Level    string                       `json:"interruption-level"`
	} `json:"aps"`
	Kind       string `json:"kind"`
	IncidentID int64  `json:"incident_id"`
	MonitorID  int64  `json:"monitor_id"`
	PanelID    string `json:"panel_id"`
}

func TestIOSPushRelay(t *testing.T) {
	t.Setenv("APNS_KEY_FILE", "")
	t.Setenv("RELAY_URL", "")
	admin, srv := setupAdminSrv(t)
	tok := mobileTokenFor(t, admin, "en-US")
	tok2 := mobileTokenFor(t, admin, "tr")

	// Yapılandırılmamış: info push=false, test 503, kanal hata verir.
	var info struct {
		Features map[string]bool `json:"features"`
		PushMode string          `json:"push_mode"`
		PanelID  string          `json:"panel_id"`
	}
	admin.mustDo("GET", "/api/mobile/info", nil, &info, 200)
	if info.Features["push"] || info.PushMode != "" {
		t.Fatalf("yapılandırılmamış panel push açık diyor: %+v", info)
	}
	// GUV3-O2: info panel_id ilk istekte de dolu ve bildirim yüküyle aynı kaynaktan.
	firstPanel := info.PanelID
	if firstPanel == "" || firstPanel != srv.iosPanelID(context.Background()) {
		t.Fatalf("info panel_id bildirimdekinden farklı: %q", firstPanel)
	}
	if st, _ := admin.mobile("POST", "/api/mobile/push/test", tok, nil); st != http.StatusConflict {
		t.Fatalf("kayıtsız cihaz testi: %d", st)
	}
	for i, tk := range []string{tok, tok2} {
		if st, b := admin.mobile("POST", "/api/mobile/push", tk, map[string]string{"token": fmt.Sprintf("%064x", i+1), "env": "sandbox"}); st != 200 {
			t.Fatalf("push kaydı: %d %s", st, b)
		}
	}
	if st, b := admin.mobile("POST", "/api/mobile/push/test", tok, nil); st != http.StatusServiceUnavailable || !strings.Contains(string(b), "RELAY_URL") {
		t.Fatalf("yapılandırılmamış test: %d %s", st, b)
	}

	relay := newFakeRelay(t)
	t.Setenv("RELAY_URL", relay.srv.URL)
	admin.mustDo("GET", "/api/mobile/info", nil, &info, 200)
	if !info.Features["push"] || info.PushMode != "relay" {
		t.Fatalf("röle ayarlı: %+v", info)
	}
	if st, b := admin.mobile("POST", "/api/mobile/push/test", tok, nil); st != 200 {
		t.Fatalf("test bildirimi: %d %s", st, b)
	}
	reqs := relay.all()
	if len(reqs) != 1 || reqs[0].Token != fmt.Sprintf("%064x", 1) || reqs[0].Env != "sandbox" || reqs[0].PanelID == "" {
		t.Fatalf("röle isteği: %+v", reqs)
	}
	// Röle kimliği herkese açık panel_id değildir; panelin sakladığı anahtardan türer ve değişmez.
	roleID := reqs[0].PanelID
	admin.mustDo("GET", "/api/mobile/info", nil, &info, 200)
	if info.PanelID == "" || roleID == info.PanelID {
		t.Fatalf("röle kimliği açık panel kimliğiyle aynı: %q", roleID)
	}
	if st, b := admin.mobile("POST", "/api/mobile/push/test", tok, nil); st != 200 {
		t.Fatalf("ikinci test bildirimi: %d %s", st, b)
	}
	if reqs = relay.all(); len(reqs) != 2 || reqs[1].PanelID != roleID {
		t.Fatalf("röle kimliği değişti: %+v", reqs)
	}
	// RELAY_KEY verilmişse o anahtar kullanılır.
	elle := apns.NewRelayKey()
	t.Setenv("RELAY_KEY", elle)
	if st, b := admin.mobile("POST", "/api/mobile/push/test", tok, nil); st != 200 {
		t.Fatalf("RELAY_KEY ile test bildirimi: %d %s", st, b)
	}
	if reqs = relay.all(); len(reqs) != 3 || reqs[2].PanelID != apns.RelayID(elle) {
		t.Fatalf("RELAY_KEY kimliği: %+v", reqs)
	}
	t.Setenv("RELAY_KEY", "")
	relay.mu.Lock()
	relay.reqs = relay.reqs[:1]
	relay.mu.Unlock()

	// Kanal: kesinti -> iki cihaza, olay kategorisi, cihaz dili.
	m := admin.push("Ödeme API")
	var ch store.Notification
	admin.mustDo("POST", "/api/notifications", map[string]any{"name": "iPhone", "type": "ios", "config": map[string]any{"users": ""}, "apply_existing": true}, &ch, 201)
	admin.mustDo("POST", "/api/notifications", map[string]any{"name": "Bozuk", "type": "ios", "config": map[string]any{"users": "yok böyle"}}, nil, 400)
	admin.mustDo("GET", "/api/push/"+m.PushToken+"?status=down&msg=x", nil, nil, 200)
	waitFor(t, "kesinti iki cihaza röleyle gitti", func() bool { return len(relay.all()) >= 3 })
	var en, tr iosTestPayload
	for _, r := range relay.all()[1:] {
		var p iosTestPayload
		json.Unmarshal(r.Payload, &p)
		if r.Token == fmt.Sprintf("%064x", 1) {
			en = p
		} else {
			tr = p
		}
		if r.CollapseID != fmt.Sprintf("inc-%d", p.IncidentID) || r.Priority != 10 || r.Expiration == 0 {
			t.Errorf("röle alanları: %+v", r)
		}
	}
	if en.Aps.Category != iosCategoryIncident || en.IncidentID == 0 || en.MonitorID != m.ID || en.Kind != notify.KindDown ||
		en.Aps.ThreadID != fmt.Sprintf("inc-%d", en.IncidentID) || en.Aps.Level != "time-sensitive" {
		t.Fatalf("olay yükü: %+v", en)
	}
	if en.Aps.Alert.Title == tr.Aps.Alert.Title || !strings.Contains(en.Aps.Alert.Title, "Ödeme API") {
		t.Fatalf("cihaz dili uygulanmadı: en=%q tr=%q", en.Aps.Alert.Title, tr.Aps.Alert.Title)
	}

	// 410: belirteç silinir, sonraki gönderimde o cihaz yok.
	relay.mu.Lock()
	relay.dead[fmt.Sprintf("%064x", 2)] = true
	relay.mu.Unlock()
	admin.mustDo("GET", "/api/push/"+m.PushToken+"?status=up", nil, nil, 200)
	waitFor(t, "düzelme bildirimi", func() bool { return len(relay.all()) >= 5 })
	var resolved iosTestPayload
	json.Unmarshal(relay.all()[3].Payload, &resolved)
	if resolved.Aps.Category != iosCategoryResolved {
		t.Fatalf("düzelme kategorisi: %+v", resolved)
	}
	// Röle isteği görünce panel 410 yanıtını henüz işlememiş olabilir: silinmesi beklenir.
	waitFor(t, "geçersiz belirtecin silinmesi (tek cihaz push açık)", func() bool {
		var devs []store.MobileDevice
		admin.mustDo("GET", "/api/mobile/devices", nil, &devs, 200)
		pushOn := 0
		for _, d := range devs {
			if d.Push {
				pushOn++
			}
		}
		return pushOn == 1
	})
	if st, _ := admin.mobile("POST", "/api/mobile/push/test", tok2, nil); st != http.StatusConflict {
		t.Fatalf("silinen belirteçle test: %d", st)
	}
}

// mobileTokenFor yönetici için mobil giriş yapıp belirteç döner.
func mobileTokenFor(t *testing.T, e *env, locale string) string {
	t.Helper()
	st, _, data := e.rawReq("POST", "/api/mobile/login", nil, map[string]any{"username": "kadir", "password": "cok-gizli-sifre",
		"device_name": "iPhone " + locale, "locale": locale, "access": "respond"})
	var r mobileLoginResp
	json.Unmarshal(data, &r)
	if st != 200 || r.Token == "" {
		t.Fatalf("mobil giriş: %d %s", st, data)
	}
	return r.Token
}
