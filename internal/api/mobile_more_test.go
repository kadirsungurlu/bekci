package api

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestMobileMore(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	ctx := context.Background()
	var mon struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "m1", "type": "push", "interval": 5000, "config": map[string]any{}}, &mon, 201)
	now := f.clk.now().UTC()
	admin.mustDo("POST", "/api/maintenance", map[string]any{"title": "Disk", "strategy": "once", "timezone": "UTC",
		"start": now.Add(2 * time.Hour).Format("2006-01-02T15:04"), "end": now.Add(3 * time.Hour).Format("2006-01-02T15:04"),
		"monitor_ids": []int64{mon.ID}}, nil, 201)
	admin.mustDo("POST", "/api/maintenance", map[string]any{"title": "Yarın", "strategy": "once", "timezone": "UTC",
		"start": now.Add(30 * time.Hour).Format("2006-01-02T15:04"), "end": now.Add(31 * time.Hour).Format("2006-01-02T15:04"),
		"monitor_ids": []int64{mon.ID}}, nil, 201)
	admin.mustDo("POST", "/api/maintenance", map[string]any{"title": "Elle", "strategy": "manual", "all_monitors": true}, nil, 201)
	admin.mustDo("POST", "/api/maintenance", map[string]any{"title": "Gece", "strategy": "recurring_daily", "timezone": "UTC",
		"start_time": now.Add(4 * time.Hour).Format("15:04"), "end_time": now.Add(5 * time.Hour).Format("15:04"), "all_monitors": true}, nil, 201)
	admin.mustDo("POST", "/api/tags", map[string]any{"name": "t", "color": "#3366cc"}, nil, 201)
	ch := store.Notification{Name: "Kanal", Type: "webhook", Config: json.RawMessage(`{"url":"http://127.0.0.1:1/x","method":"POST"}`), Active: true}
	if err := f.st.CreateNotification(ctx, &ch, false); err != nil {
		t.Fatal(err)
	}
	ts := now.Unix()
	f.st.SetChannelSend(ctx, ch.ID, ts-60, "")
	f.st.SetChannelSend(ctx, ch.ID, ts-60, "hata")
	f.st.SetChannelSend(ctx, ch.ID, ts-3*86400-7200, "")
	f.st.SetChannelSend(ctx, ch.ID, ts-20*86400, "") // 14 günün dışında
	admin.newUser("izci", store.RoleViewer, nil)
	admin.newUser("editci", store.RoleEditor, nil)

	type more struct {
		Maint struct {
			Active, Planned int
			Strip           []mobileMaintBlock
		}
		Tags        int
		Probes      []mobileMoreProbe
		StatusPages *int `json:"status_pages"`
		Channels    []mobileMoreChannel
		Users       *int               `json:"users"`
		AuditLast   *int64             `json:"audit_last"`
		License     *mobileMoreLicense `json:"license"`
	}
	get := func(user, pw string) more {
		t.Helper()
		st, lr, data := admin.mobileLogin(f, map[string]any{"username": user, "password": pw, "device_name": user})
		if st != 200 {
			t.Fatalf("giriş %s: %d %s", user, st, data)
		}
		f.resetLimiter()
		code, body := admin.mobile("GET", "/api/mobile/more", lr.Token, nil)
		if code != 200 {
			t.Fatalf("%s more: %d %s", user, code, body)
		}
		var m more
		if err := json.Unmarshal(body, &m); err != nil {
			t.Fatal(err)
		}
		return m
	}
	a := get("kadir", "cok-gizli-sifre")
	if a.Maint.Active != 1 || a.Maint.Planned != 3 || a.Tags != 1 || a.Users == nil || *a.Users != 3 || a.AuditLast == nil ||
		a.License == nil || a.StatusPages == nil || len(a.Channels) != 1 {
		t.Fatalf("yönetici: %+v", a)
	}
	// şerit: elle (süren) + Disk + Gece; yarınki dışarıda
	titles := map[string]bool{}
	for _, b := range a.Maint.Strip {
		titles[b.Title] = true
		if b.Start >= ts+86400 {
			t.Errorf("24 saat dışı blok: %+v", b)
		}
	}
	if len(a.Maint.Strip) != 3 || !titles["Elle"] || !titles["Disk"] || !titles["Gece"] || !a.Maint.Strip[0].Ongoing {
		t.Fatalf("şerit: %+v", a.Maint.Strip)
	}
	c := a.Channels[0]
	if len(c.Sends14) != 14 || len(c.Fails14) != 14 || c.Sends14[13] != 2 || c.Fails14[13] != 1 || c.Sends14[10] != 1 || c.Sends14[0] != 0 {
		t.Fatalf("kanal: %+v", c)
	}
	e := get("editci", "kalici-sifre-1")
	if e.StatusPages == nil || len(e.Channels) != 1 || e.Users != nil || e.AuditLast != nil || e.License != nil {
		t.Fatalf("düzenleyici: %+v", e)
	}
	v := get("izci", "kalici-sifre-1")
	if v.StatusPages != nil || v.Channels != nil || v.Users != nil || v.License != nil || v.Maint.Active != 1 || v.Tags != 1 {
		t.Fatalf("izleyici: %+v", v)
	}
	// web oturumu da kullanabilir
	admin.mustDo("GET", "/api/mobile/more", nil, nil, 200)
}

func TestNotificationActive(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	ctx := context.Background()
	cfg := `{"url":"http://127.0.0.1:1/x","method":"POST","secret":"cok-gizli","headers":"X-Token: abc"}`
	ch := store.Notification{Name: "Kanal", Type: "webhook", Config: json.RawMessage(cfg), Active: true}
	if err := f.st.CreateNotification(ctx, &ch, false); err != nil {
		t.Fatal(err)
	}
	path := fmt.Sprintf("/api/notifications/%d/active", ch.ID)
	admin.mustDo("PUT", path, map[string]any{"active": false}, nil, 200)
	got, _ := f.st.GetNotification(ctx, ch.ID)
	if got.Active || string(got.Config) != string(ch.Config) || got.Name != "Kanal" {
		t.Fatalf("kapatma: active=%v config=%s", got.Active, got.Config)
	}
	admin.mustDo("PUT", path, map[string]any{}, nil, 400)
	admin.mustDo("PUT", "/api/notifications/999/active", map[string]any{"active": true}, nil, 404)
	list, _ := f.st.ListAudit(ctx, 0, 5)
	if len(list) == 0 || list[0].Action != "notification.disable" {
		t.Fatalf("audit: %+v", list)
	}
	viewer, _ := admin.newUser("izci", store.RoleViewer, nil)
	viewer.mustDo("PUT", path, map[string]any{"active": true}, nil, 403)
	admin.newUser("editci", store.RoleEditor, nil)
	// mobil: müdahale düzeyinde yönetim kapalı, yönetim düzeyinde açık
	for _, c := range []struct {
		access string
		want   int
	}{{mobileRespond, 403}, {mobileManage, 200}} {
		st, lr, data := admin.mobileLogin(f, map[string]any{"username": "editci", "password": "kalici-sifre-1", "access": c.access, "device_name": c.access})
		if st != 200 {
			t.Fatalf("giriş: %d %s", st, data)
		}
		f.resetLimiter()
		if code, body := admin.mobile("PUT", path, lr.Token, map[string]any{"active": true}); code != c.want {
			t.Fatalf("%s: %d %s", c.access, code, body)
		}
	}
	got, _ = f.st.GetNotification(ctx, ch.ID)
	if !got.Active || string(got.Config) != string(ch.Config) {
		t.Fatalf("açma: %+v", got)
	}
}

// P11: mobil istemci gelişmiş alanları göndermezse mevcut değerler korunur;
// web PUT tam kayıt sayılır (bugünkü davranış).
func TestMobileMonitorPartialPut(t *testing.T) {
	f := newFeatureEnv(t)
	admin := f.env
	ctx := context.Background()
	httpCfg := map[string]any{"url": "https://example.com/a", "method": "POST", "headers": "X-A: 1", "body": `{"x":1}`,
		"ignore_tls": true, "keyword": "ok", "basic_user": "u", "basic_pass": "gizli-parola"}
	pgCfg := map[string]any{"host": "db.local", "port": 5432, "username": "u", "password": "pg-gizli", "database": "app",
		"query": "SELECT count(*) FROM jobs", "expected": "0", "sslmode": "require"}
	type mon struct {
		ID int64 `json:"id"`
	}
	var h, p mon
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "web", "type": "http", "interval": 5000, "description": "açıklama",
		"slow_ms": 800, "max_retries": 3, "config": httpCfg}, &h, 201)
	admin.mustDo("POST", "/api/monitors", map[string]any{"name": "pg", "type": "postgres", "interval": 5000, "config": pgCfg}, &p, 201)

	st, lr, data := admin.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre", "access": mobileManage, "device_name": "tel"})
	if st != 200 {
		t.Fatalf("giriş: %d %s", st, data)
	}
	// mobil: yalnız ad, aralık ve URL
	if code, body := admin.mobile("PUT", fmt.Sprintf("/api/monitors/%d", h.ID), lr.Token, map[string]any{
		"name": "web2", "type": "http", "interval": 6000, "config": map[string]any{"url": "https://example.com/b"}}); code != 200 {
		t.Fatalf("mobil http: %d %s", code, body)
	}
	m, _ := f.st.GetMonitor(ctx, h.ID)
	var c map[string]any
	json.Unmarshal(m.Config, &c)
	if m.Name != "web2" || m.Interval != 6000 || m.Description != "açıklama" || m.SlowMs != 800 || m.MaxRetries != 3 ||
		c["url"] != "https://example.com/b" || c["headers"] != "X-A: 1" || c["body"] != `{"x":1}` || c["ignore_tls"] != true ||
		c["keyword"] != "ok" || c["method"] != "POST" || c["basic_pass"] != "gizli-parola" {
		t.Fatalf("mobil http korunmadı: %+v %s", m, m.Config)
	}
	if code, body := admin.mobile("PUT", fmt.Sprintf("/api/monitors/%d", p.ID), lr.Token, map[string]any{
		"name": "pg2", "config": map[string]any{"host": "db2.local"}}); code != 200 {
		t.Fatalf("mobil pg: %d %s", code, body)
	}
	m, _ = f.st.GetMonitor(ctx, p.ID)
	c = nil
	json.Unmarshal(m.Config, &c)
	if m.Name != "pg2" || m.Type != "postgres" || m.Interval != 5000 || c["host"] != "db2.local" || c["query"] != "SELECT count(*) FROM jobs" ||
		c["expected"] != "0" || c["sslmode"] != "require" || c["password"] != "pg-gizli" || c["database"] != "app" {
		t.Fatalf("mobil pg korunmadı: %+v %s", m, m.Config)
	}
	// web: gövde tam kayıttır, gönderilmeyen gelişmiş alan silinir (değişmedi)
	admin.mustDo("PUT", fmt.Sprintf("/api/monitors/%d", h.ID), map[string]any{"name": "web3", "type": "http", "interval": 5000,
		"config": map[string]any{"url": "https://example.com/c"}}, nil, 200)
	m, _ = f.st.GetMonitor(ctx, h.ID)
	c = nil
	json.Unmarshal(m.Config, &c)
	if c["headers"] != nil && c["headers"] != "" || m.Description != "" || m.SlowMs != 0 {
		t.Fatalf("web davranışı değişmiş: %+v %s", m, m.Config)
	}
}
