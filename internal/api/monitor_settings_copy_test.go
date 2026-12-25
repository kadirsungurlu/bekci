package api

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// settingsMonitor sonradan eklenen bütün ayarları varsayılandan farklı monitör.
func settingsMonitor(e *env, name string, parent, server int64) monitorView {
	e.t.Helper()
	var m monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{
		"name": name, "type": "http", "interval": 60000, "config": map[string]any{"url": "http://127.0.0.1:9/" + name},
		"runbook_url": "https://wiki.example.com/" + name, "recovery_retries": 3, "flap_changes": 5, "flap_window_min": 45,
		"domain_expiry": false, "slow_ms": 700, "slow_checks": 4, "slow_factor": 2.5, "slow_min_ms": 150,
		"depends_on": parent, "server_id": server,
	}, &m, 201)
	return m
}

func checkSettings(t *testing.T, got, want store.Monitor, parent int64) {
	t.Helper()
	pick := func(m store.Monitor) string {
		return fmt.Sprintf("runbook=%s düzelme=%d kararsızlık=%d/%d alanadı=%v yavaş=%d/%d/%g/%d sunucu=%d",
			m.RunbookURL, m.RecoveryRetries, m.FlapChanges, m.FlapWindowMin, m.DomainExpiry,
			m.SlowMs, m.SlowChecks, m.SlowFactor, m.SlowMinMs, m.ServerID)
	}
	if g, w := pick(got), pick(want); g != w {
		t.Errorf("ayarlar kayboldu:\n var: %s\n beklenen: %s", g, w)
	}
	if got.DependsOn != parent {
		t.Errorf("üst monitör %d, %d bekleniyordu", got.DependsOn, parent)
	}
}

func TestCloneKeepsAllSettings(t *testing.T) {
	a, srv := setupAdminSrv(t)
	ctx := context.Background()
	var ps createdProbe
	a.mustDo("POST", "/api/servers", map[string]any{"name": "Sunucu"}, &ps, 201)
	parent := a.httpMonitor("Geçit", "http://127.0.0.1:9/g")
	src := settingsMonitor(a, "site", parent.ID, ps.Probe.ID)
	want, err := srv.store.GetMonitor(ctx, src.ID)
	if err != nil || want.RecoveryRetries != 3 || want.ServerID != ps.Probe.ID || want.DomainExpiry {
		t.Fatalf("kaynak: %+v %v", want, err)
	}
	var cp monitorView
	a.mustDo("POST", fmt.Sprintf("/api/monitors/%d/clone", src.ID), nil, &cp, 201)
	got, err := srv.store.GetMonitor(ctx, cp.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkSettings(t, got, want, parent.ID)
}

func TestRestoreKeepsAllSettings(t *testing.T) {
	a, srv := setupAdminSrv(t)
	ctx := context.Background()
	byName := func() map[string]store.Monitor {
		list, err := srv.store.ListMonitors(ctx)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]store.Monitor{}
		for _, m := range list {
			out[m.Name] = m
		}
		return out
	}
	var ps createdProbe
	a.mustDo("POST", "/api/servers", map[string]any{"name": "Sunucu"}, &ps, 201)
	// Üst monitör dosyada alttan SONRA gelsin: bağ kayıt sırasına dayanmamalı.
	child := settingsMonitor(a, "site", 0, ps.Probe.ID)
	parent := a.httpMonitor("Geçit", "http://127.0.0.1:9/g")
	cm := byName()["site"]
	cm.DependsOn = parent.ID
	if err := srv.store.UpdateMonitor(ctx, &cm, nil, false); err != nil || child.ID != cm.ID {
		t.Fatal(err)
	}
	want := byName()["site"]
	_, raw := a.exportDoc()

	a.importDoc("/api/import?mode=replace&confirm=yes", json.RawMessage(raw), 200)
	after := byName()
	if after["site"].ID == want.ID {
		t.Fatal("monitör yeniden oluşturulmadı")
	}
	checkSettings(t, after["site"], want, after["Geçit"].ID)

	// Ekle modunda üst monitör zaten varsa bağ var olana kurulur.
	a.mustDo("DELETE", fmt.Sprintf("/api/monitors/%d", after["site"].ID), nil, nil, 200)
	a.importDoc("/api/import", json.RawMessage(raw), 200)
	again := byName()
	checkSettings(t, again["site"], want, after["Geçit"].ID)
}

// Elle düzenlenmiş dosya döngü, kendine bağ ya da olmayan üst içerebilir: bağ
// uyarıyla atılır, monitörler yine aktarılır.
func TestImportDropsBrokenDependsOn(t *testing.T) {
	a, srv := setupAdminSrv(t)
	mon := func(id, dep int64, name string) map[string]any {
		return map[string]any{"id": id, "name": name, "type": "http", "active": false, "interval": 60000, "timeout": 5,
			"config": map[string]any{"url": "http://127.0.0.1:9/" + name}, "depends_on": dep}
	}
	a.httpMonitor("Boş", "http://127.0.0.1:9/bos")
	_, raw := a.exportDoc()
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	doc["monitors"] = []any{mon(101, 102, "a"), mon(102, 101, "b"), mon(103, 103, "kendi"), mon(104, 999, "yok"), mon(105, 101, "c")}
	sum := a.importDoc("/api/import", doc, 200)
	if sum.Created.Monitors != 5 {
		t.Fatalf("özet: %+v", sum)
	}
	warned := 0
	for _, it := range sum.Items {
		if strings.Contains(strings.Join(it.Messages, " "), "Üst monitör") {
			warned++
		}
	}
	list, err := srv.store.ListMonitors(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	id, dep := map[string]int64{}, map[string]int64{}
	for _, m := range list {
		id[m.Name], dep[m.Name] = m.ID, m.DependsOn
	}
	// a <-> b döngüsünde yalnız kapatan bağ atılır.
	if dep["a"] != 0 && dep["b"] != 0 {
		t.Errorf("döngü içeri alındı: %v", dep)
	}
	if dep["kendi"] != 0 || dep["yok"] != 0 || dep["c"] != id["a"] {
		t.Errorf("bağlar: %v (kimlikler %v)", dep, id)
	}
	if warned != 3 {
		t.Errorf("%d uyarı, 3 bekleniyordu: %+v", warned, sum.Items)
	}
}
