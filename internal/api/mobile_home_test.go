package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

type homeV2 struct {
	Dial struct {
		H24          []int    `json:"h24"`
		D30          []int    `json:"d30"`
		Uptime24h    *float64 `json:"uptime_24h"`
		Uptime30d    *float64 `json:"uptime_30d"`
		Incidents30d int      `json:"incidents_30d"`
	} `json:"dial"`
	Monitors []struct {
		ID        int64    `json:"id"`
		Name      string   `json:"name"`
		Status    int      `json:"status"`
		Uptime24h *float64 `json:"uptime_24h"`
		H         []*int64 `json:"h"`
		D         []int    `json:"d"`
		LastPing  *int64   `json:"last_ping"`
	} `json:"monitors"`
	ProblemMonitors []struct {
		ID        int64             `json:"id"`
		Pings     []*int64          `json:"pings"`
		LocStates []json.RawMessage `json:"loc_states"`
	} `json:"problem_monitors"`
	Summary json.RawMessage `json:"summary"`
}

// home_v2: kadran (veri yok -1, kısmi 1, kesinti 2), izleyici satırları, sorun
// kartı çizgisi ve müşteri kısıtı. Saat dilimleri: 23 = içinde bulunulan saat.
func TestMobileHomeV2(t *testing.T) {
	f := newServersEnv(t)
	admin := f.env
	ctx := context.Background()
	mk := func(name string) int64 {
		var m struct {
			ID int64 `json:"id"`
		}
		admin.mustDo("POST", "/api/monitors", map[string]any{"name": name, "type": "push", "interval": 3600, "config": map[string]any{}}, &m, 201)
		return m.ID
	}
	a, b, c := mk("A"), mk("B"), mk("C")
	now := time.Now().Unix()
	hour := now - now%3600
	beat := func(id, at int64, st int, ping int64) {
		t.Helper()
		if err := f.st.RecordBeat(ctx, store.BeatUpdate{Beat: store.Beat{MonitorID: id, Time: at, Status: st, PingMs: ping}}); err != nil {
			t.Fatal(err)
		}
	}
	// Saat 20: B tamamen çalışmıyor (2). Saat 22: A temiz, B kısmi (1).
	beat(b, hour-3*3600+10, store.StatusDown, -1)
	beat(b, hour-3*3600+20, store.StatusDown, -1)
	beat(a, hour-3600+10, store.StatusUp, 100)
	beat(a, hour-3600+20, store.StatusUp, 120)
	beat(b, hour-3600+10, store.StatusUp, 50)
	beat(b, hour-3600+20, store.StatusDown, -1)
	// Saat 21: A'da kısmi kesinti olayı (atışı yok, olay 1 yapar).
	if _, err := f.st.StartPartialIncident(ctx, a, hour-2*3600+100, "kısmi", nil); err != nil {
		t.Fatal(err)
	}
	if _, _, err := f.st.ResolvePartialIncident(ctx, a, hour-2*3600+200); err != nil {
		t.Fatal(err)
	}

	var cust struct {
		ID int64 `json:"id"`
	}
	admin.mustDo("POST", "/api/users", map[string]any{"username": "musteri", "password": "musteri-sifre-1", "role": store.RoleViewer,
		"all_monitors": false, "monitor_ids": []int64{a}}, &cust, 201)
	mc := admin.loginAs("musteri", "musteri-sifre-1")
	mc.mustDo("POST", "/api/auth/password", map[string]string{"current": "musteri-sifre-1", "new": "musteri-sifre-2"}, nil, 200)

	get := func(user, pass string) homeV2 {
		t.Helper()
		st, lr, data := admin.mobileLogin(f, map[string]any{"username": user, "password": pass})
		if st != 200 {
			t.Fatalf("giriş %s: %d %s", user, st, data)
		}
		st, data = admin.mobile("GET", "/api/mobile/home", lr.Token, nil)
		var h homeV2
		if err := json.Unmarshal(data, &h); st != 200 || err != nil || len(h.Summary) == 0 {
			t.Fatalf("home: %d %s", st, data)
		}
		if len(h.Dial.H24) != 24 || len(h.Dial.D30) != 30 {
			t.Fatalf("kadran boyu: %s", data)
		}
		return h
	}

	h := get("kadir", "cok-gizli-sifre")
	if h.Dial.H24[0] != -1 || h.Dial.H24[20] != 2 || h.Dial.H24[21] != 1 || h.Dial.H24[22] != 1 || h.Dial.H24[23] != -1 {
		t.Errorf("h24: %v", h.Dial.H24)
	}
	if h.Dial.D30[0] != -1 || h.Dial.Uptime24h == nil || *h.Dial.Uptime24h != 50 || h.Dial.Uptime30d == nil {
		t.Errorf("d30/oran: %v %v %v", h.Dial.D30, h.Dial.Uptime24h, h.Dial.Uptime30d)
	}
	if len(h.Monitors) != 3 {
		t.Fatalf("satırlar: %+v", h.Monitors)
	}
	rows := map[int64]int{}
	for i, m := range h.Monitors {
		rows[m.ID] = i
		if len(m.H) != 24 || len(m.D) != 24 {
			t.Fatalf("satır boyu: %+v", m)
		}
	}
	ra, rb, rc := h.Monitors[rows[a]], h.Monitors[rows[b]], h.Monitors[rows[c]]
	if ra.H[22] == nil || *ra.H[22] != 110 || ra.D[22] != 0 || ra.Uptime24h == nil || *ra.Uptime24h != 100 || ra.LastPing == nil || *ra.LastPing != 120 {
		t.Errorf("A satırı: %+v", ra)
	}
	if rb.D[20] != 1 || rb.D[22] != 1 || rb.H[20] != nil || rb.Uptime24h == nil || *rb.Uptime24h != 25 || rb.LastPing != nil {
		t.Errorf("B satırı: %+v", rb)
	}
	if rc.Uptime24h != nil || rc.H[22] != nil || rc.D[22] != 0 {
		t.Errorf("C satırı (veri yok): %+v", rc)
	}
	if len(h.ProblemMonitors) != 1 || h.ProblemMonitors[0].ID != b {
		t.Fatalf("sorunlu: %+v", h.ProblemMonitors)
	}
	p := h.ProblemMonitors[0]
	if len(p.Pings) != 4 || p.Pings[0] != nil || p.Pings[2] == nil || *p.Pings[2] != 50 || p.LocStates == nil {
		t.Errorf("pings/loc_states: %+v", p)
	}

	// Müşteri yalnız A'yı görür: kadran da yalnız A'dan.
	hc := get("musteri", "musteri-sifre-2")
	if len(hc.Monitors) != 1 || hc.Monitors[0].ID != a || len(hc.ProblemMonitors) != 0 {
		t.Fatalf("müşteri satırları: %+v %+v", hc.Monitors, hc.ProblemMonitors)
	}
	if hc.Dial.H24[20] != -1 || hc.Dial.H24[21] != 1 || hc.Dial.H24[22] != 0 || *hc.Dial.Uptime24h != 100 {
		t.Errorf("müşteri kadranı: %v", hc.Dial.H24)
	}

	// info: home_v2
	_, _, data := admin.rawReq("GET", "/api/mobile/info", nil, nil)
	var info struct {
		Features map[string]bool `json:"features"`
	}
	if json.Unmarshal(data, &info); !info.Features["home_v2"] {
		t.Errorf("features: %s", data)
	}
}
