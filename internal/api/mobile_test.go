package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestMobileScopeAllows(t *testing.T) {
	yes := [][2]string{
		{"GET", "/api/summary"}, {"GET", "/api/monitors"}, {"GET", "/api/monitors/3/series"}, {"GET", "/api/monitors/3/beats"},
		{"GET", "/api/incidents"}, {"GET", "/api/incidents/4"}, {"GET", "/api/servers/7"}, {"GET", "/api/maintenance"},
		{"GET", "/api/maintenance/2"}, {"GET", "/api/events"}, {"GET", "/api/mobile/home"}, {"GET", "/api/mobile/devices"}, {"GET", "/api/mobile/more"}, {"GET", "/api/monitors/3/incidents"},
		{"GET", "/api/servers/7/stats"},
		{"POST", "/api/incidents/4/ack"}, {"DELETE", "/api/incidents/4/ack"}, {"POST", "/api/incidents/4/snooze"},
		{"DELETE", "/api/incidents/4/snooze"}, {"POST", "/api/maintenance/2/pause"}, {"POST", "/api/maintenance/2/resume"},
		{"POST", "/api/maintenance/2/end"}, {"POST", "/api/mobile/maintenance"}, {"POST", "/api/mobile/push"},
		{"DELETE", "/api/mobile/push"}, {"DELETE", "/api/mobile/devices/5"},
		{"POST", "/api/monitors/3/pause"}, {"POST", "/api/monitors/3/resume"}, {"POST", "/api/mobile/devices/current/manage"},
		{"POST", "/api/mobile/devices/current/key"},
	}
	no := [][2]string{
		{"GET", "/api/api-keys"}, {"GET", "/api/users"}, {"GET", "/api/settings"}, {"GET", "/api/export"}, {"GET", "/api/audit"},
		{"GET", "/api/notifications"}, {"GET", "/metrics"}, {"GET", "/api/probes"}, {"GET", "/api/topology"},
		{"POST", "/api/monitors"}, {"PUT", "/api/monitors/3"}, {"DELETE", "/api/monitors/3"}, {"POST", "/api/monitors/3/clone"},
		{"POST", "/api/maintenance"}, {"PUT", "/api/maintenance/2"}, {"DELETE", "/api/maintenance/2"},
		{"POST", "/api/incidents"}, {"DELETE", "/api/incidents/4"}, {"POST", "/api/auth/password"}, {"POST", "/api/users"},
		{"POST", "/api/api-keys"}, {"POST", "/api/mobile/devices/current/x"}, {"DELETE", "/api/mobile/devices/x"}, {"POST", "/api/mobile/login"}, {"GET", "/api/maintenance/x"},
	}
	for _, c := range yes {
		if !scopeAllows(store.ScopeMobile, false, c[0], c[1]) {
			t.Errorf("%s %s izinli olmalı", c[0], c[1])
		}
	}
	for _, c := range no {
		if scopeAllows(store.ScopeMobile, false, c[0], c[1]) {
			t.Errorf("%s %s kapalı olmalı", c[0], c[1])
		}
	}
	if scopeAllows("bilinmeyen", true, "GET", "/api/summary") || !scopeAllows(store.ScopeFull, false, "DELETE", "/api/users/1") {
		t.Error("diğer kapsamlar")
	}
}

type mobileLoginResp struct {
	Token             string `json:"token"`
	TwoFactorRequired bool   `json:"two_factor_required"`
	Challenge         string `json:"challenge"`
	Role              string `json:"role"`
	ReadOnly          bool   `json:"read_only"`
	Device            struct {
		ID      int64 `json:"id"`
		Current bool  `json:"current"`
	} `json:"device"`
}

func (e *env) mobile(method, path string, tok string, body any) (int, []byte) {
	e.t.Helper()
	st, _, data := e.rawReq(method, path, bearer(tok), body)
	return st, data
}

func (e *env) mobileLogin(f *fenv, body map[string]any) (int, mobileLoginResp, []byte) {
	e.t.Helper()
	st, _, data := e.rawReq("POST", "/api/mobile/login", nil, body)
	var r mobileLoginResp
	json.Unmarshal(data, &r)
	return st, r, data
}

func TestMobileLoginFlow(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	creds := map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "device_name": "Kadir iPhone", "app_version": "1.0", "locale": "tr"}

	// info kimliksiz
	st, _, data := admin.rawReq("GET", "/api/mobile/info", nil, nil)
	var info struct {
		App       string `json:"app"`
		MobileAPI int    `json:"mobile_api"`
	}
	json.Unmarshal(data, &info)
	if st != 200 || info.App != "bekci" || info.MobileAPI != mobileAPIVersion {
		t.Fatalf("info: %d %s", st, data)
	}

	// yanlış parola
	bad := map[string]any{"username": "kadir", "password": "yanlis", "device_name": "x"}
	if st, _, _ := admin.mobileLogin(f, bad); st != 401 {
		t.Errorf("yanlış parola: %d", st)
	}
	f.resetLimiter()

	// geçersiz platform
	if st, _, _ := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "platform": "palm"}); st != 400 {
		t.Errorf("platform: %d", st)
	}

	st, lr, data := admin.mobileLogin(f, creds)
	if st != 200 || !strings.HasPrefix(lr.Token, "ubm_") || lr.Role != store.RoleAdmin || !lr.Device.Current {
		t.Fatalf("giriş: %d %s", st, data)
	}
	tok := lr.Token

	// listeler: kendi cihazı, current
	var devs []struct {
		ID      int64  `json:"id"`
		Name    string `json:"name"`
		Current bool   `json:"current"`
	}
	st, data = admin.mobile("GET", "/api/mobile/devices", tok, nil)
	json.Unmarshal(data, &devs)
	if st != 200 || len(devs) != 1 || devs[0].Name != "Kadir iPhone" || !devs[0].Current {
		t.Fatalf("liste: %d %s", st, data)
	}
	// web oturumu da listeleyebilir (current yok)
	var webDevs []struct{ Current bool }
	admin.mustDo("GET", "/api/mobile/devices", nil, &webDevs, 200)
	if len(webDevs) != 1 || webDevs[0].Current {
		t.Errorf("web listesi: %+v", webDevs)
	}
	// ubm anahtarı api-keys listesinde görünmez
	var keys []apiKeyView
	admin.mustDo("GET", "/api/api-keys", nil, &keys, 200)
	for _, k := range keys {
		if k.Scope == store.ScopeMobile {
			t.Error("mobil anahtar api-keys listesinde")
		}
	}

	// izinli: home, özet; yönetim ucu 403 mobile_manage_off, izin dışı 403 mobile_scope
	if st, data := admin.mobile("GET", "/api/mobile/home", tok, nil); st != 200 {
		t.Errorf("home: %d %s", st, data)
	}
	for _, c := range [][3]string{{"GET", "/api/users", "mobile_manage_off"}, {"GET", "/api/settings", "mobile_manage_off"},
		{"GET", "/api/api-keys", "mobile_scope"}, {"POST", "/api/monitors", "mobile_manage_off"}, {"GET", "/api/audit", "mobile_manage_off"},
		{"PUT", "/api/settings", "mobile_scope"}} {
		st, data := admin.mobile(c[0], c[1], tok, nil)
		if st != 403 || !strings.Contains(string(data), `"`+c[2]+`"`) {
			t.Errorf("%s %s: %d %s", c[0], c[1], st, data)
		}
	}
	// mobil belirteç mobil giriş uçlarını kullanamaz; başka belirteç türü push'ta 400
	if st, _ := admin.mobile("POST", "/api/mobile/push", tok, map[string]string{"token": "zz", "env": "sandbox"}); st != 400 {
		t.Errorf("geçersiz push: %d", st)
	}
	push := map[string]string{"token": strings.Repeat("ab", 32), "env": "sandbox", "locale": "tr"}
	if st, data := admin.mobile("POST", "/api/mobile/push", tok, push); st != 200 {
		t.Errorf("push: %d %s", st, data)
	}
	d, err := f.st.GetMobileDevice(t.Context(), devs[0].ID)
	if err != nil || d.PushToken == "" || d.PushEnv != "sandbox" {
		t.Errorf("push kaydı: %+v %v", d, err)
	}
	if st, _ := admin.mobile("DELETE", "/api/mobile/push", tok, nil); st != 200 {
		t.Errorf("push sil: %d", st)
	}

	// iptal: web oturumundan; sonra belirteç 401
	admin.mustDo("DELETE", "/api/mobile/devices/"+itoa(devs[0].ID), nil, nil, 200)
	if st, _ := admin.mobile("GET", "/api/mobile/home", tok, nil); st != 401 {
		t.Errorf("iptal sonrası: %d", st)
	}
	admin.mustDo("DELETE", "/api/mobile/devices/"+itoa(devs[0].ID), nil, nil, 404)
}

func TestMobileReadOnlyAndRoles(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	// salt okunur giriş: rol viewer, ack 403
	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "read_only": true})
	if st != 200 || lr.Role != store.RoleViewer || !lr.ReadOnly {
		t.Fatalf("salt okunur: %d %s", st, data)
	}
	if st, _ := admin.mobile("POST", "/api/mobile/maintenance", lr.Token, map[string]any{"minutes": 5, "all_monitors": true}); st != 403 {
		t.Errorf("izleyici bakım: %d", st)
	}
	if st, _ := admin.mobile("GET", "/api/mobile/home", lr.Token, nil); st != 200 {
		t.Errorf("izleyici home: %d", st)
	}
}

func TestMobileTwoFactorAndRevokeOnPassword(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	secret, used, _ := f.enable2FA(admin, "cok-gizli-sifre")
	f.resetLimiter()
	creds := map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "device_name": "iPad"}
	st, lr, data := admin.mobileLogin(f, creds)
	if st != 202 || !lr.TwoFactorRequired || lr.Challenge == "" || lr.Token != "" {
		t.Fatalf("2FA adımı: %d %s", st, data)
	}
	// yanlış kod
	_, _, data = admin.rawReq("POST", "/api/mobile/login/2fa", nil, map[string]any{"challenge": lr.Challenge, "code": "000000", "device_name": "iPad"})
	if strings.Contains(string(data), "ubm_") {
		t.Fatal("yanlış kodla belirteç")
	}
	f.clk.advance(time.Minute)
	code := f.code(secret)
	if code == used {
		f.clk.advance(30 * time.Second)
		code = f.code(secret)
	}
	st, _, data = admin.rawReq("POST", "/api/mobile/login/2fa", nil, map[string]any{"challenge": lr.Challenge, "code": code, "device_name": "iPad"})
	var ok mobileLoginResp
	json.Unmarshal(data, &ok)
	if st != 200 || !strings.HasPrefix(ok.Token, "ubm_") {
		t.Fatalf("2FA giriş: %d %s", st, data)
	}
	if st, _ := admin.mobile("GET", "/api/mobile/home", ok.Token, nil); st != 200 {
		t.Fatalf("home: %d", st)
	}
	// parola değişince mobil cihazlar iptal olur
	admin.mustDo("POST", "/api/auth/password", map[string]string{"current": "cok-gizli-sifre", "new": "yepyeni-gizli-sifre"}, nil, 200)
	if st, _ := admin.mobile("GET", "/api/mobile/home", ok.Token, nil); st != 401 {
		t.Errorf("parola sonrası: %d", st)
	}
}

func TestMobileLoginRateLimit(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	var last int
	for i := 0; i < 12; i++ {
		last, _, _ = admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "yanlis"})
	}
	if last != http.StatusTooManyRequests {
		t.Errorf("hız sınırı: %d", last)
	}
	// doğru parola da kilitliyken reddedilir
	if st, _, _ := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre"}); st != http.StatusTooManyRequests {
		t.Errorf("kilitli giriş: %d", st)
	}
	// info sınırı
	f.s.mobileInfoLimiter = newIPLimiter(2)
	var n429 int
	for i := 0; i < 4; i++ {
		if st, _, _ := admin.rawReq("GET", "/api/mobile/info", nil, nil); st == 429 {
			n429++
		}
	}
	if n429 == 0 {
		t.Error("info sınırı yok")
	}
}

func TestMobileHomeAndQuickMaintenance(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	_, lr, _ := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre"})
	var m struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "site", "type": "push", "interval": 86400, "config": map[string]any{}}, &m, 201)

	st, data := admin.mobile("POST", "/api/mobile/maintenance", lr.Token, map[string]any{"minutes": 0, "all_monitors": true})
	if st != 400 {
		t.Errorf("süre 0: %d %s", st, data)
	}
	if st, _ := admin.mobile("POST", "/api/mobile/maintenance", lr.Token, map[string]any{"minutes": 30}); st != 400 {
		t.Errorf("hedefsiz: %d", st)
	}
	var mv struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	st, data = admin.mobile("POST", "/api/mobile/maintenance", lr.Token, map[string]any{"title": "Yükseltme", "minutes": 30, "monitor_ids": []int64{m.ID}})
	json.Unmarshal(data, &mv)
	if st != 201 || mv.ID == 0 {
		t.Fatalf("hızlı bakım: %d %s", st, data)
	}
	var home struct {
		Summary         json.RawMessage `json:"summary"`
		OpenIncidents   []any           `json:"open_incidents"`
		ProblemMonitors []any           `json:"problem_monitors"`
		ProblemServers  []any           `json:"problem_servers"`
		Maintenance     []struct {
			ID int64 `json:"id"`
		} `json:"maintenance"`
	}
	st, data = admin.mobile("GET", "/api/mobile/home", lr.Token, nil)
	if err := json.Unmarshal(data, &home); st != 200 || err != nil || len(home.Summary) == 0 ||
		home.OpenIncidents == nil || home.ProblemMonitors == nil || home.ProblemServers == nil {
		t.Fatalf("home: %d %s", st, data)
	}
	found := false
	for _, x := range home.Maintenance {
		found = found || x.ID == mv.ID
	}
	if !found {
		t.Errorf("süren bakım home'da yok: %s", data)
	}
	// bitirme izinli
	if st, data := admin.mobile("POST", "/api/maintenance/"+itoa(mv.ID)+"/end", lr.Token, nil); st != 200 {
		t.Errorf("bakım bitir: %d %s", st, data)
	}
}

// firing_detail: eşiği aşan disk kuralı anlık değer, eşik, bölüm ve birimle gelir;
// eski firing alanı da kalır.
func TestMobileHomeFiringDetail(t *testing.T) {
	f := newServersEnv(t)
	admin := f.env
	var cp serverSetup
	admin.mustDo("POST", "/api/servers", map[string]any{"name": "Disk"}, &cp, 201)
	admin.mustDo("PUT", "/api/servers/"+itoa(cp.Probe.ID)+"/alerts", map[string]any{"alerts": []map[string]any{
		{"metric": "disk", "threshold": 60, "minutes": 1, "active": true},
	}}, nil, 200)
	if code, _, body := admin.rawReq("POST", "/api/probe/metrics", bearer(cp.Token), testSample(5)); code != 204 {
		t.Fatalf("örnek: %d %s", code, body)
	}
	_, lr, _ := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre"})
	var home struct {
		ProblemServers []struct {
			Firing       []string `json:"firing"`
			FiringDetail []struct {
				Metric    string   `json:"metric"`
				Mount     string   `json:"mount"`
				Value     *float64 `json:"value"`
				Threshold *float64 `json:"threshold"`
				Unit      string   `json:"unit"`
			} `json:"firing_detail"`
		} `json:"problem_servers"`
	}
	st, data := admin.mobile("GET", "/api/mobile/home", lr.Token, nil)
	if err := json.Unmarshal(data, &home); st != 200 || err != nil || len(home.ProblemServers) != 1 {
		t.Fatalf("home: %d %s", st, data)
	}
	ps := home.ProblemServers[0]
	if len(ps.Firing) != 1 || ps.Firing[0] != "disk" || len(ps.FiringDetail) != 1 {
		t.Fatalf("firing: %s", data)
	}
	d := ps.FiringDetail[0]
	if d.Metric != "disk" || d.Mount != "/" || d.Unit != "%" || d.Value == nil || *d.Value != 71 || d.Threshold == nil || *d.Threshold != 60 {
		t.Errorf("detay: %s", data)
	}
}
