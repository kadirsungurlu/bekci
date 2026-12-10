package engine

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func meshFallbackEvents(t *testing.T, st *store.Store, id int64) []store.IncidentEvent {
	t.Helper()
	evs, err := st.IncidentEvents(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	var out []store.IncidentEvent
	for _, ev := range evs {
		if ev.Kind == store.EventMeshFallback {
			out = append(out, ev)
		}
	}
	return out
}

// 446: ajan Main'e ulaşamazken yedek kanaldan bildirdi; Main dönünce outbox
// yüklenir. Main aynı kesintiyi açınca bildirim göndermez, olay geçmişinde
// "<ajan> bildirdi" görünür; düzelme bildirimi gider.
func TestMeshOutboxSuppressesDuplicate(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	var ps []store.Probe
	for _, n := range []string{"A", "B", "C"} {
		p := f.probe(t, n, true)
		if err := f.st.SetProbeNotifyOffline(ctx, p.ID, true); err != nil {
			t.Fatal(err)
		}
		ps = append(ps, p)
	}
	a, b, c := ps[0].ID, ps[1].ID, ps[2].ID
	var known map[int64]bool
	beatSeen := func(alive, seen []int64) {
		ts := f.clock.Unix()
		var links []store.ProbeLink
		for _, src := range alive {
			f.st.TouchProbe(ctx, src, ts, "10.0.0.1", "v1", "")
			f.e.ProbeHeartbeat(src, f.clock)
			for _, dst := range []int64{a, b, c} {
				if dst == src {
					continue
				}
				st := store.LinkDown
				for _, x := range seen {
					if x == dst {
						st = store.LinkUp
					}
				}
				links = append(links, store.ProbeLink{Src: src, Dst: dst, State: st, UpdatedAt: ts})
			}
		}
		if err := f.st.UpsertProbeLinks(ctx, links); err != nil {
			t.Fatal(err)
		}
	}
	beat := func(alive ...int64) { beatSeen(alive, alive) }
	beat(a, b, c)
	known = f.e.scanProbes(ctx, nil)
	// C susar: eşler 3 ping sonra kopuk raporlar (TestMeshNodeVerdict ile aynı).
	silence := func() {
		for i := 0; i < 15; i++ {
			f.clock = f.clock.Add(2 * time.Second)
			if i < 7 {
				beatSeen([]int64{a, b}, []int64{a, b, c})
			} else {
				beat(a, b)
			}
			known = f.e.scanProbes(ctx, known)
		}
	}
	for i := 0; i < 12; i++ { // ısınma
		f.clock = f.clock.Add(2 * time.Second)
		beat(a, b, c)
		known = f.e.scanProbes(ctx, known)
	}
	// B, Main kapalıyken yedek kanaldan bildirmişti; Main döndü, outbox geldi.
	rep := mesh.Report{Owner: b, Names: mesh.Names{mesh.MainID: "Main", b: "B"},
		Verdict: mesh.Evaluate([]int64{mesh.MainID, b}, []mesh.Edge{{Src: b, Dst: mesh.MainID, State: mesh.StateDown}})}
	f.e.MeshOutbox([]MeshFallback{{Probe: b, Name: "B", SentAt: f.clock.Add(-time.Minute), Channels: 1, Report: rep}}, f.clock)
	silence() // Main olay açar ama bildirmez
	if k := f.n.kinds(); len(k) != 0 {
		t.Fatalf("ajan bildirmişken Main yeniden bildirdi: %v", k)
	}
	id, _, _ := f.st.OpenMeshIncidentData(ctx)
	if id == 0 {
		t.Fatal("mesh olayı açılmalı")
	}
	fb := meshFallbackEvents(t, f.st, id)
	if len(fb) != 1 || fb[0].Message != "B" {
		t.Fatalf("olay geçmişinde 'B bildirdi' yok: %+v", fb)
	}
	for i := 0; i < 6; i++ {
		f.clock = f.clock.Add(2 * time.Second)
		beat(a, b, c)
		known = f.e.scanProbes(ctx, known)
	}
	if k := f.n.kinds(); len(k) != 1 || k[0] != notify.KindMeshResolved {
		t.Fatalf("düzelme: %v", k)
	}
	silence() // sonraki kesinti outbox'sız: Main bildirir
	if k := f.n.kinds(); len(k) != 2 || k[1] != notify.KindMesh {
		t.Fatalf("ikinci kesinti bildirilmeli: %v", k)
	}
}

// 446: Main'in hiç görmediği kesinti (Main kapalıydı, döndüğünde ağ sağlıklı):
// bekleme süresi dolunca kapanmış mesh olayı yazılır, bildirim gitmez.
func TestMeshOutboxRecordsUnseenOutage(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	a := f.probe(t, "A", true).ID
	b := f.probe(t, "B", true).ID
	beat := func() {
		ts := f.clock.Unix()
		for _, src := range []int64{a, b} {
			f.st.TouchProbe(ctx, src, ts, "10.0.0.1", "v1", "")
			f.e.ProbeHeartbeat(src, f.clock)
		}
		f.st.UpsertProbeLinks(ctx, []store.ProbeLink{{Src: a, Dst: b, State: store.LinkUp, UpdatedAt: ts},
			{Src: b, Dst: a, State: store.LinkUp, UpdatedAt: ts}})
	}
	known := f.e.scanProbes(ctx, nil)
	sent := f.clock.Add(-10 * time.Minute)
	rep := mesh.Report{Owner: a, Names: mesh.Names{mesh.MainID: "Main", a: "A"},
		Verdict: mesh.Evaluate([]int64{mesh.MainID, a}, []mesh.Edge{{Src: a, Dst: mesh.MainID, State: mesh.StateDown}})}
	f.e.MeshOutbox([]MeshFallback{{Probe: a, Name: "A", SentAt: sent, Channels: 2, Report: rep}}, f.clock)
	recv := f.clock
	for i := 0; i < 40; i++ { // 80 sn: ısınma + bekleme süresi
		f.clock = f.clock.Add(2 * time.Second)
		beat()
		known = f.e.scanProbes(ctx, known)
	}
	// Sorun bildirimi gitmez (ajan gönderdi); "düzeldi" yalnız yedek kanallara.
	if k := f.n.kinds(); len(k) != 1 || k[0] != notify.KindMeshResolved {
		t.Fatalf("yalnız düzeldi bildirimi beklenir: %v", k)
	}
	f.n.mu.Lock()
	ok := f.n.events[0]
	f.n.mu.Unlock()
	if !ok.MeshFallback || ok.Downtime != recv.Sub(sent) || ok.IncidentID == 0 {
		t.Fatalf("düzeldi bildirimi: fallback=%v süre=%v olay=%d", ok.MeshFallback, ok.Downtime, ok.IncidentID)
	}
	id, err := f.st.MeshIncidentAt(ctx, sent.Unix(), 0)
	if err != nil || id == 0 {
		t.Fatalf("kapanmış mesh olayı yok: %d %v", id, err)
	}
	inc, err := f.st.GetIncident(ctx, id)
	if err != nil {
		t.Fatal(err)
	}
	if inc.StartedAt != sent.Unix() || inc.ResolvedAt != recv.Unix() {
		t.Fatalf("olay aralığı: %+v", inc)
	}
	if fb := meshFallbackEvents(t, f.st, id); len(fb) != 1 || fb[0].Message != "A" {
		t.Fatalf("olay geçmişi: %+v", fb)
	}
	if open, _, _ := f.st.OpenMeshIncidentData(ctx); open != 0 {
		t.Fatal("açık olay kalmamalı")
	}
	if ok.IncidentID != id {
		t.Fatalf("düzeldi bildirimi başka olaya: %d != %d", ok.IncidentID, id)
	}
}
