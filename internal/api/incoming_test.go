package api

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/engine"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func amBody(status string, alerts ...string) string {
	return fmt.Sprintf(`{"version":"4","status":%q,"receiver":"bekci","alerts":[%s]}`, status, strings.Join(alerts, ","))
}

func amAlert(status, fp, name, sev string) string {
	ends := "0001-01-01T00:00:00Z"
	if status == "resolved" {
		ends = "2026-12-15T10:05:00Z"
	}
	return fmt.Sprintf(`{"status":%q,"fingerprint":%q,"labels":{"alertname":%q,"severity":%q},"annotations":{"summary":"%s yüksek"},"startsAt":"2026-12-15T10:00:00Z","endsAt":%q}`,
		status, fp, name, sev, name, ends)
}

type incomingResp struct {
	OK       bool `json:"ok"`
	Opened   int  `json:"opened"`
	Resolved int  `json:"resolved"`
	Updated  int  `json:"updated"`
	Ignored  int  `json:"ignored"`
	Paused   bool `json:"paused"`
}

func TestIncomingEndpoint(t *testing.T) {
	var st *store.Store
	e := newEnv(t, func(s *Server) { st = s.store })
	hooks := &hookReceiver{}
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p notify.WebhookPayload
		json.NewDecoder(r.Body).Decode(&p)
		hooks.mu.Lock()
		hooks.events = append(hooks.events, p)
		hooks.mu.Unlock()
	}))
	defer hookSrv.Close()

	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("POST", "/api/notifications", map[string]any{
		"name": "Kanca", "type": "webhook", "is_default": true, "config": map[string]any{"url": hookSrv.URL},
	}, nil, 201)
	var mon monitorView
	e.mustDo("POST", "/api/monitors", map[string]any{"name": "Prometheus", "type": "incoming", "interval": 60000,
		"config": map[string]any{"down_severities": []string{"critical"}}}, &mon, 201)
	token, err := st.RotateIncomingToken(context.Background(), mon.ID, time.Now().Unix())
	if err != nil {
		t.Fatal(err)
	}

	post := func(path, auth, body string) (int, incomingResp) {
		t.Helper()
		req, _ := http.NewRequest("POST", e.srv.URL+path, strings.NewReader(body))
		req.Header.Set("Content-Type", "application/json")
		if auth != "" {
			req.Header.Set("Authorization", "Bearer "+auth)
		}
		resp, err := http.DefaultClient.Do(req) // oturum ve X-Uptime yok: CSRF muaf olmalı
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out incomingResp
		data, _ := io.ReadAll(resp.Body)
		json.Unmarshal(data, &out)
		return resp.StatusCode, out
	}
	status := func() int {
		var d struct{ Monitor monitorView }
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d", mon.ID), nil, &d, 200)
		return d.Monitor.Status
	}

	// Yanlış belirteç ve tür dışı: 404.
	if c, _ := post("/api/incoming/bki_yanlis", "", amBody("firing", amAlert("firing", "a1", "Disk", "critical"))); c != 404 {
		t.Fatalf("yanlış belirteç: %d", c)
	}
	if c, _ := post("/api/incoming", "", amBody("firing", amAlert("firing", "a1", "Disk", "critical"))); c != 404 {
		t.Fatalf("belirteçsiz: %d", c)
	}
	// Biçim hatası 400.
	if c, _ := post("/api/incoming/"+token, "", `{"alerts":`); c != 400 {
		t.Fatalf("bozuk gövde: %d", c)
	}
	// Gövde sınırı 413.
	big := `{"version":"4","status":"firing","alerts":[],"pad":"` + strings.Repeat("x", 1<<20) + `"}`
	if c, _ := post("/api/incoming/"+token, "", big); c != 413 {
		t.Fatalf("büyük gövde: %d", c)
	}

	// Kritik uyarı: olay açılır, monitör DOWN, bildirim gider.
	c, r := post("/api/incoming/"+token, "", amBody("firing", amAlert("firing", "a1", "Disk", "critical")))
	if c != 200 || r.Opened != 1 {
		t.Fatalf("firing: %d %+v", c, r)
	}
	if s := status(); s != store.StatusDown {
		t.Fatalf("durum DOWN olmalı: %d", s)
	}
	waitFor(t, "incoming bildirimi", func() bool { return slices.Contains(hooks.kinds(), notify.KindIncoming) })
	hooks.mu.Lock()
	first := hooks.events[0]
	hooks.mu.Unlock()
	if first.Alert == nil || first.Alert.Fingerprint != "a1" || first.Alert.Severity != "critical" {
		t.Fatalf("webhook alert alanı: %+v", first.Alert)
	}

	// Aynı uyarı tekrar (Bearer ile): yalnız güncellenir, yeni bildirim yok.
	c, r = post("/api/incoming", token, amBody("firing", amAlert("firing", "a1", "Disk", "critical"), amAlert("firing", "w1", "Bellek", "warning")))
	if c != 200 || r.Updated != 1 || r.Opened != 1 {
		t.Fatalf("tekrar: %d %+v", c, r)
	}
	var list []map[string]any
	e.mustDo("GET", fmt.Sprintf("/api/monitors/%d/incidents", mon.ID), nil, &list, 200)
	if len(list) != 2 {
		t.Fatalf("2 olay bekleniyordu: %d", len(list))
	}

	// Kritik çözülür: uyarı açık kaldığı için UP (D3), düzelme bildirimi gider.
	c, r = post("/api/incoming/"+token, "", amBody("resolved", amAlert("resolved", "a1", "Disk", "critical"), amAlert("resolved", "yok", "Yok", "critical")))
	if c != 200 || r.Resolved != 1 || r.Ignored != 1 {
		t.Fatalf("resolved: %d %+v", c, r)
	}
	if s := status(); s != store.StatusUp {
		t.Fatalf("durum UP olmalı: %d", s)
	}
	waitFor(t, "incoming_resolved bildirimi", func() bool { return slices.Contains(hooks.kinds(), notify.KindIncomingResolved) })
	n := 0
	for _, k := range hooks.kinds() {
		if k == notify.KindIncoming {
			n++
		}
	}
	if n != 2 { // a1 + w1; a1 tekrarı bildirim üretmez
		t.Fatalf("incoming bildirim sayısı %d, 2 bekleniyordu: %v", n, hooks.kinds())
	}

	// Duraklatılmış monitör: 200 paused.
	e.mustDo("POST", fmt.Sprintf("/api/monitors/%d/pause", mon.ID), nil, nil, 200)
	c, r = post("/api/incoming/"+token, "", amBody("firing", amAlert("firing", "a2", "CPU", "critical")))
	if c != 200 || !r.Paused || r.Ignored != 1 {
		t.Fatalf("duraklatılmış: %d %+v", c, r)
	}
}

func TestIncomingMaskLogPath(t *testing.T) {
	if got := maskLogPath("/api/incoming/bki_gizli"); got != "/api/incoming/***" {
		t.Fatal(got)
	}
}

// D9 kota olayı, D2 değişiklik kaydı ve bağımlılık bastırması.
func TestIncomingQuotaChangeDepends(t *testing.T) {
	old := engine.IncomingMaxOpen
	engine.IncomingMaxOpen = 2
	defer func() { engine.IncomingMaxOpen = old }()
	var st *store.Store
	e := newEnv(t, func(s *Server) { st = s.store })
	hooks := &hookReceiver{}
	hookSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var p notify.WebhookPayload
		json.NewDecoder(r.Body).Decode(&p)
		hooks.mu.Lock()
		hooks.events = append(hooks.events, p)
		hooks.mu.Unlock()
	}))
	defer hookSrv.Close()
	e.mustDo("POST", "/api/auth/setup", map[string]string{"username": "kadir", "password": "cok-gizli-sifre"}, nil, 200)
	e.mustDo("POST", "/api/notifications", map[string]any{
		"name": "Kanca", "type": "webhook", "is_default": true, "config": map[string]any{"url": hookSrv.URL},
	}, nil, 201)
	ctx := context.Background()
	newMon := func(name string, dep int64) (monitorView, string) {
		var m monitorView
		b := map[string]any{"name": name, "type": "incoming", "interval": 60000, "config": map[string]any{"down_severities": []string{"critical"}}}
		if dep > 0 {
			b["depends_on"] = dep
		}
		e.mustDo("POST", "/api/monitors", b, &m, 201)
		tok, err := st.RotateIncomingToken(ctx, m.ID, time.Now().Unix())
		if err != nil {
			t.Fatal(err)
		}
		return m, tok
	}
	post := func(tok, body string) incomingResp {
		t.Helper()
		resp, err := http.Post(e.srv.URL+"/api/incoming/"+tok, "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var out incomingResp
		json.NewDecoder(resp.Body).Decode(&out)
		if resp.StatusCode != 200 {
			t.Fatalf("durum %d", resp.StatusCode)
		}
		return out
	}
	type inc struct {
		ID         int64  `json:"id"`
		Cause      string `json:"cause"`
		ResolvedAt *int64 `json:"resolved_at"`
	}
	incidents := func(id int64) []inc {
		var l []inc
		e.mustDo("GET", fmt.Sprintf("/api/monitors/%d/incidents", id), nil, &l, 200)
		return l
	}
	events := func(id int64) []store.IncidentEvent {
		var d struct{ Events []store.IncidentEvent }
		e.mustDo("GET", fmt.Sprintf("/api/incidents/%d", id), nil, &d, 200)
		return d.Events
	}
	hasKind := func(evs []store.IncidentEvent, kind, sub string) bool {
		return slices.ContainsFunc(evs, func(ev store.IncidentEvent) bool { return ev.Kind == kind && strings.Contains(ev.Message, sub) })
	}

	mon, tok := newMon("Prometheus", 0)
	r := post(tok, amBody("firing", amAlert("firing", "a1", "Disk", "critical"), amAlert("firing", "a2", "CPU", "critical"), amAlert("firing", "a3", "Ağ", "critical")))
	if r.Opened != 2 || r.Ignored != 1 {
		t.Fatalf("kota: %+v", r)
	}
	var quota, a1 inc
	for _, i := range incidents(mon.ID) {
		switch i.Cause {
		case "Uyarı kotası doldu":
			quota = i
		case "Disk yüksek":
			a1 = i
		}
	}
	if quota.ID == 0 || a1.ID == 0 {
		t.Fatalf("kota ya da a1 olayı yok: %+v", incidents(mon.ID))
	}
	// Kota doluyken ikinci aşım yeni olay açmaz, kayıt ekler.
	post(tok, amBody("firing", amAlert("firing", "a4", "Bellek", "critical")))
	if n := len(incidents(mon.ID)); n != 3 {
		t.Fatalf("3 olay bekleniyordu: %d", n)
	}
	if !hasKind(events(quota.ID), store.EventChange, "kota") {
		t.Fatalf("kota kaydı yok: %+v", events(quota.ID))
	}
	// D2: şiddet değişti -> change kaydı, yeni bildirim yok.
	if r := post(tok, amBody("firing", amAlert("firing", "a1", "Disk", "warning"))); r.Updated != 1 {
		t.Fatalf("güncelleme: %+v", r)
	}
	if !hasKind(events(a1.ID), store.EventChange, "critical -> warning") {
		t.Fatalf("şiddet kaydı yok: %+v", events(a1.ID))
	}
	// a1 çözülünce açık sayı sınırın altına iner: kota olayı kapanır.
	post(tok, amBody("resolved", amAlert("resolved", "a1", "Disk", "warning")))
	for _, i := range incidents(mon.ID) {
		if i.ID == quota.ID && i.ResolvedAt == nil {
			t.Fatal("kota olayı kapanmadı")
		}
	}

	// Bağımlılık: üst DOWN iken açılan uyarının sorun ve düzelme bildirimi gitmez.
	parent, _ := newMon("Üst", 0)
	if err := st.RecordBeat(ctx, store.BeatUpdate{Beat: store.Beat{MonitorID: parent.ID, Time: time.Now().Unix(),
		Status: store.StatusDown, PingMs: -1, Message: "kapalı"}, LastChangeAt: time.Now().Unix()}); err != nil {
		t.Fatal(err)
	}
	child, ctok := newMon("Alt", parent.ID)
	before := len(hooks.kinds())
	post(ctok, amBody("firing", amAlert("firing", "c1", "Servis", "critical")))
	l := incidents(child.ID)
	if len(l) != 1 || !hasKind(events(l[0].ID), store.EventDependency, "Üst") {
		t.Fatalf("bağımlılık kaydı yok: %+v", l)
	}
	post(ctok, amBody("resolved", amAlert("resolved", "c1", "Servis", "critical")))
	time.Sleep(300 * time.Millisecond)
	hooks.mu.Lock()
	for _, ev := range hooks.events[before:] {
		if ev.Alert != nil && ev.Alert.Fingerprint == "c1" {
			t.Fatalf("bastırılmış uyarı bildirildi: %+v", ev)
		}
	}
	hooks.mu.Unlock()
}
