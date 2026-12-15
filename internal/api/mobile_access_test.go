package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Yönetim düzeyi uçları ve panelde kalanlar (MOBIL-TASARIM-2 3.1 / 3.2).
var (
	mobileManageCases = [][2]string{
		{"POST", "/api/monitors"}, {"PUT", "/api/monitors/3"}, {"DELETE", "/api/monitors/3"}, {"POST", "/api/monitors/3/clone"},
		{"POST", "/api/monitors/bulk"}, {"PUT", "/api/monitors/3/notifications"}, {"PUT", "/api/monitors/3/tags"},
		{"PUT", "/api/monitors/3/locations"}, {"GET", "/api/monitors/3/locations"},
		{"POST", "/api/incidents"}, {"PUT", "/api/incidents/4"}, {"DELETE", "/api/incidents/4"},
		{"POST", "/api/incidents/4/updates"}, {"DELETE", "/api/incidents/4/updates/9"},
		{"POST", "/api/maintenance"}, {"PUT", "/api/maintenance/2"}, {"DELETE", "/api/maintenance/2"},
		{"GET", "/api/status-pages"}, {"GET", "/api/status-pages/1/announcements"}, {"POST", "/api/status-pages/1/announcements"},
		{"PUT", "/api/announcements/5"}, {"DELETE", "/api/announcements/5"},
		{"GET", "/api/notifications"}, {"POST", "/api/notifications/test"}, {"PUT", "/api/notifications/2/active"},
		{"GET", "/api/tags"}, {"POST", "/api/tags"}, {"PUT", "/api/tags/1"}, {"DELETE", "/api/tags/1"},
		{"PUT", "/api/servers/7/alerts"}, {"PUT", "/api/servers/7/notifications"}, {"PUT", "/api/servers/7/inventory/certs/ab12"},
		{"GET", "/api/servers/7/checks"}, {"PUT", "/api/servers/7/checks/raid"},
		{"GET", "/api/probes"}, {"POST", "/api/probes/2/update"}, {"POST", "/api/probes/update-all"}, {"GET", "/api/mesh"},
		{"GET", "/api/users"}, {"PUT", "/api/users/3"}, {"POST", "/api/users/3/2fa/reset"},
		{"GET", "/api/audit"}, {"GET", "/api/audit/facets"}, {"GET", "/api/settings"}, {"GET", "/api/license/detail"},
		{"PUT", "/api/mobile/devices/5/manage"},
	}
	mobilePanelOnly = [][2]string{
		{"GET", "/api/export"}, {"POST", "/api/export"}, {"POST", "/api/import"}, {"POST", "/api/import/uptime-kuma"},
		{"PUT", "/api/settings"}, {"PUT", "/api/license"}, {"POST", "/api/license/lease"}, {"POST", "/api/license/refresh"},
		{"DELETE", "/api/license"}, {"GET", "/api/settings/oidc"}, {"PUT", "/api/settings/oidc"},
		{"GET", "/api/api-keys"}, {"POST", "/api/api-keys"}, {"DELETE", "/api/api-keys/1"},
		{"POST", "/api/users"}, {"DELETE", "/api/users/3"}, {"POST", "/api/users/3/password"},
		{"POST", "/api/status-pages"}, {"PUT", "/api/status-pages/1"}, {"PUT", "/api/status-pages/1/logo"},
		{"DELETE", "/api/status-pages/1/logo"}, {"DELETE", "/api/status-pages/1"},
		{"POST", "/api/probes"}, {"POST", "/api/probes/2/token"}, {"PUT", "/api/probes/2"}, {"DELETE", "/api/probes/2"},
		{"POST", "/api/servers"}, {"POST", "/api/notifications"}, {"PUT", "/api/notifications/2"},
		{"DELETE", "/api/notifications/2"}, {"PUT", "/api/servers/7/inventory/certs/a/b"}, {"POST", "/api/auth/password"},
	}
)

func TestMobileScopeCodes(t *testing.T) {
	for _, c := range mobileManageCases {
		if got := mobileScopeCode(false, c[0], c[1]); got != "mobile_manage_off" {
			t.Errorf("%s %s yönetim kapalı: %q", c[0], c[1], got)
		}
		if got := mobileScopeCode(true, c[0], c[1]); got != "" {
			t.Errorf("%s %s yönetim açık: %q", c[0], c[1], got)
		}
	}
	for _, c := range mobilePanelOnly {
		for _, m := range []bool{false, true} {
			if got := mobileScopeCode(m, c[0], c[1]); got != "mobile_scope" {
				t.Errorf("%s %s panelde kalmalı (manage=%v): %q", c[0], c[1], m, got)
			}
		}
	}
	// müdahale düzeyi uçları yönetim kapalıyken de açık
	for _, c := range [][2]string{{"POST", "/api/monitors/3/pause"}, {"POST", "/api/incidents/4/ack"}, {"GET", "/api/summary"}} {
		if got := mobileScopeCode(false, c[0], c[1]); got != "" {
			t.Errorf("%s %s: %q", c[0], c[1], got)
		}
	}
}

// Uç x düzey x rol: sonuç ok (kapsam ve rol geçti), role (403 rol), off
// (403 mobile_manage_off), scope (403 mobile_scope).
func TestMobileAccessMatrix(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	var mon struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "m1", "type": "push", "interval": 5000, "config": map[string]any{}}, &mon, 201)
	_, viewerU := admin.newUser("izci", store.RoleViewer, nil)
	_, editorU := admin.newUser("editci", store.RoleEditor, nil)
	pw := map[string]string{"kadir": "cok-gizli-sifre", "izci": "kalici-sifre-1", "editci": "kalici-sifre-1"}

	type ep struct {
		method, path string
		body         any
		min          string // panel rolü sarmalayıcısı
		level        string // respond | manage | panel
	}
	eps := []ep{
		{"GET", "/api/summary", nil, store.RoleViewer, mobileWatch},
		{"POST", fmt.Sprintf("/api/monitors/%d/pause", mon.ID), nil, store.RoleEditor, mobileRespond},
		{"POST", fmt.Sprintf("/api/monitors/%d/resume", mon.ID), nil, store.RoleEditor, mobileRespond},
		{"GET", "/api/tags", nil, store.RoleViewer, mobileManage},
		{"POST", "/api/tags", map[string]any{"name": "t", "color": "#3366cc"}, store.RoleEditor, mobileManage},
		{"POST", fmt.Sprintf("/api/monitors/%d/clone", mon.ID), nil, store.RoleEditor, mobileManage},
		{"GET", "/api/users", nil, store.RoleAdmin, mobileManage},
		{"PUT", fmt.Sprintf("/api/users/%d", viewerU.ID), map[string]any{"username": "izci", "role": "viewer"}, store.RoleAdmin, mobileManage},
		{"POST", fmt.Sprintf("/api/users/%d/2fa/reset", editorU.ID), nil, store.RoleAdmin, mobileManage},
		{"GET", "/api/audit", nil, store.RoleAdmin, mobileManage},
		{"GET", "/api/settings", nil, store.RoleAdmin, mobileManage},
		{"PUT", "/api/settings", map[string]any{}, store.RoleAdmin, "panel"},
		{"POST", "/api/users", map[string]any{"username": "x", "role": "viewer", "password": "uzun-sifre-1"}, store.RoleAdmin, "panel"},
		{"POST", fmt.Sprintf("/api/users/%d/password", viewerU.ID), map[string]any{"password": "uzun-sifre-2"}, store.RoleAdmin, "panel"},
		{"GET", "/api/api-keys", nil, store.RoleViewer, "panel"},
		{"GET", "/api/export", nil, store.RoleAdmin, "panel"},
		{"POST", "/api/probes", map[string]any{"name": "p"}, store.RoleAdmin, "panel"},
	}
	rank := map[string]int{mobileWatch: 0, mobileRespond: 1, mobileManage: 2}
	for _, user := range []string{"izci", "editci", "kadir"} {
		for _, access := range []string{mobileWatch, mobileRespond, mobileManage} {
			st, lr, data := admin.mobileLogin(f, map[string]any{"username": user, "password": pw[user], "access": access, "device_name": user + "-" + access})
			if st != 200 {
				t.Fatalf("giriş %s %s: %d %s", user, access, st, data)
			}
			f.resetLimiter()
			role := lr.Role
			for _, e := range eps {
				want := "ok"
				switch {
				case e.level == "panel":
					want = "scope"
				case rank[access] < rank[e.level] && e.level == mobileManage:
					want = "off"
				case store.RoleRank(role) < store.RoleRank(e.min):
					want = "role"
				}
				if want == "ok" {
					b, _ := json.Marshal(e.body)
					if d, _ := dangerousMobile(e.method, e.path, b, 0); d {
						want = "confirm" // anahtarsız cihaz: 428 no_key (mobile_confirm_test.go)
					}
				}
				code, body := admin.mobile(e.method, e.path, lr.Token, e.body)
				var out struct {
					Code string `json:"code"`
				}
				json.Unmarshal(body, &out)
				got := "ok"
				switch {
				case code == 403 && out.Code == "mobile_scope":
					got = "scope"
				case code == 403 && out.Code == "mobile_manage_off":
					got = "off"
				case code == 403:
					got = "role"
				case code == 428:
					got = "confirm"
				case code == 401:
					got = "401"
				}
				if got != want {
					t.Errorf("%s/%s/%s %s %s: %s (%d %s), beklenen %s", user, access, role, e.method, e.path, got, code, strings.TrimSpace(string(body)), want)
				}
			}
		}
	}
}

func TestMobileManageToggle(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	priv, pub := newConfirmKey(t)
	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "read_only": true, "confirm_key": pub})
	if st != 200 || lr.Role != store.RoleViewer {
		t.Fatalf("giriş: %d %s", st, data)
	}
	d, _ := f.st.GetMobileDevice(t.Context(), lr.Device.ID)
	if d.Manage || d.ConfirmKey == "" || d.ConfirmKeyAt == 0 {
		t.Fatalf("cihaz: %+v", d)
	}
	// yönetim kapalı: mobile_manage_off
	if code, body := admin.mobile("GET", "/api/users", lr.Token, nil); code != 403 || !strings.Contains(string(body), "mobile_manage_off") {
		t.Fatalf("kapalı: %d %s", code, body)
	}
	// parolasız açma reddedilir, parola ile açılır ve rol sahibinin rolüne çıkar
	noPw := []byte(`{"on":true}`)
	if code, _ := admin.rawReqBody("POST", "/api/mobile/devices/current/manage", lr.Token,
		signConfirm(t, priv, "POST", "/api/mobile/devices/current/manage", f.s.now().Unix(), noPw), noPw); code != 400 {
		t.Fatalf("parolasız açma: %d", code)
	}
	f.resetLimiter()
	// anahtarlı cihazda açma imza ister
	openBody := []byte(`{"on":true,"password":"cok-gizli-sifre"}`)
	if code, reason := admin.confirmReq("POST", "/api/mobile/devices/current/manage", lr.Token, "", openBody); code != 428 || reason != "missing" {
		t.Fatalf("imzasız açma: %d %s", code, reason)
	}
	onay := signConfirm(t, priv, "POST", "/api/mobile/devices/current/manage", f.s.now().Unix(), openBody)
	code, body := admin.rawReqBody("POST", "/api/mobile/devices/current/manage", lr.Token, onay, openBody)
	if code != 200 || !strings.Contains(string(body), `"access":"manage"`) {
		t.Fatalf("açma: %d %s", code, body)
	}
	if code, _ := admin.mobile("GET", "/api/users", lr.Token, nil); code != 200 {
		t.Fatalf("yönetim açık kullanıcılar: %d", code)
	}
	// panel anahtarı kapanınca cihaz en çok müdahale düzeyinde
	var set map[string]any
	admin.mustDo("GET", "/api/settings", nil, &set, 200)
	set["mobile_manage"] = false
	admin.mustDo("PUT", "/api/settings", set, nil, 200)
	if code, body := admin.mobile("GET", "/api/users", lr.Token, nil); code != 403 || !strings.Contains(string(body), "mobile_manage_off") {
		t.Fatalf("panel kapalı: %d %s", code, body)
	}
	var devs []mobileDeviceView
	admin.mustDo("GET", "/api/mobile/devices", nil, &devs, 200)
	if len(devs) != 1 || devs[0].Access != mobileRespond || !devs[0].Manage {
		t.Fatalf("liste: %+v", devs)
	}
	var info struct {
		Features map[string]bool `json:"features"`
	}
	_, _, ib := admin.rawReq("GET", "/api/mobile/info", nil, nil)
	json.Unmarshal(ib, &info)
	if info.Features["mobile_manage"] {
		t.Fatal("info mobile_manage kapalı olmalı")
	}
	f.clk.advance(time.Second) // yeni imza (tekrar önbelleği)
	if code, _ := admin.rawReqBody("POST", "/api/mobile/devices/current/manage", lr.Token,
		signConfirm(t, priv, "POST", "/api/mobile/devices/current/manage", f.s.now().Unix(), openBody), openBody); code != 403 {
		t.Fatalf("panel kapalıyken açma: %d", code)
	}
	set["mobile_manage"] = true
	admin.mustDo("PUT", "/api/settings", set, nil, 200)
	// web oturumundan (yönetici) kapat; işlem kaydı
	admin.mustDo("PUT", fmt.Sprintf("/api/mobile/devices/%d/manage", lr.Device.ID), map[string]any{"on": false}, nil, 200)
	if code, _ := admin.mobile("GET", "/api/users", lr.Token, nil); code != 403 {
		t.Fatalf("kapatma sonrası: %d", code)
	}
	// mobil belirteçle yazmada işlem kaydı "Mobil cihaz: <ad>"
	_, _, data = admin.rawReq("POST", "/api/mobile/login", nil, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "access": "manage", "device_name": "Telefon"})
	var lr2 mobileLoginResp
	json.Unmarshal(data, &lr2)
	if code, body := admin.mobile("POST", "/api/tags", lr2.Token, map[string]any{"name": "mobil", "color": "#3366cc"}); code != 201 && code != 200 {
		t.Fatalf("etiket: %d %s", code, body)
	}
	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit", nil, &audit, 200)
	var on, off, tag bool
	for _, a := range audit {
		switch a.Action {
		case "mobile_device.manage_on":
			on = true
		case "mobile_device.manage_off":
			off = true
		}
		if strings.HasPrefix(a.Action, "tag.") && strings.Contains(a.Detail, "Mobil cihaz: Telefon") {
			tag = true
		}
	}
	if !on || !off || !tag {
		t.Fatalf("işlem kaydı on=%v off=%v tag=%v", on, off, tag)
	}
}

// RegisterMobileRoute ile açılan eklenti ucu müdahale düzeyinde açık, benzer
// ama kayıtsız uç kapalı kalır.
func TestMobileExtRoute(t *testing.T) {
	old := mobileExtRes
	t.Cleanup(func() { mobileExtRes = old })
	if got := mobileScopeCode(false, "GET", "/api/pro/ornek/simdi"); got != "mobile_scope" {
		t.Fatalf("kayıtsız: %q", got)
	}
	RegisterMobileRoute(`^(GET|POST) /api/pro/ornek/[0-9]+/simdi$`)
	for _, c := range [][2]string{{"GET", "/api/pro/ornek/2/simdi"}, {"HEAD", "/api/pro/ornek/2/simdi"}, {"POST", "/api/pro/ornek/2/simdi"}} {
		if got := mobileScopeCode(false, c[0], c[1]); got != "" {
			t.Errorf("%s %s: %q", c[0], c[1], got)
		}
	}
	for _, c := range [][2]string{{"DELETE", "/api/pro/ornek/2/simdi"}, {"GET", "/api/pro/ornek/x/simdi"}, {"GET", "/api/pro/ornek/2/simdi/x"}} {
		if got := mobileScopeCode(false, c[0], c[1]); got != "mobile_scope" {
			t.Errorf("%s %s kapalı kalmalı: %q", c[0], c[1], got)
		}
	}
}
