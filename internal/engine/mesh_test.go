package engine

import (
	"context"
	"strconv"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Üç kontrol noktası; C'nin ajanı durur: tekil probe_offline gitmez, bir panel
// aralığı sonra tek mesh bildirimi ("C genel erişim sorunu") gider; C dönünce
// mesh_resolved. Durmuş C'nin eski "up" raporları ölçülemiyor sayılır.
func TestMeshNodeVerdict(t *testing.T) {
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
	// seen: eşlerin "up" gördüğü düğümler (ajan durunca eşler 3 ping = 15 sn
	// sonra kopuk raporlar; Main de 15 sn'de çevrimdışı der).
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
	known := f.e.scanProbes(ctx, nil)
	// Isınma (eşik + panel aralığı = 20 sn) boyunca karar verilmez.
	for i := 0; i < 12; i++ {
		f.clock = f.clock.Add(2 * time.Second)
		beat(a, b, c)
		known = f.e.scanProbes(ctx, known)
	}
	if k := f.n.kinds(); len(k) != 0 {
		t.Fatalf("sağlıklı ağda bildirim: %v", k)
	}
	for i := 0; i < 15; i++ { // 30 sn: C sustu
		f.clock = f.clock.Add(2 * time.Second)
		if i < 7 {
			beatSeen([]int64{a, b}, []int64{a, b, c})
			known = f.e.scanProbes(ctx, known)
			continue
		}
		beat(a, b)
		known = f.e.scanProbes(ctx, known)
	}
	k := f.n.kinds()
	if len(k) != 1 || k[0] != notify.KindMesh {
		t.Fatalf("tek mesh bildirimi beklenirdi: %v", k)
	}
	ev := f.n.events[0]
	if ev.Mesh == nil || ev.Mesh.Verdict.Key() != "node:"+strconv.FormatInt(c, 10)+";" || len(ev.MeshProbes) != 1 || ev.MeshProbes[0] != c {
		t.Fatalf("yorum: %+v %v", ev.Mesh, ev.MeshProbes)
	}
	if len(ev.Image) < 8 || string(ev.Image[1:4]) != "PNG" {
		t.Fatalf("mesh bildiriminde şema PNG'si yok (%d bayt)", len(ev.Image))
	}
	if p := ev.Mesh.Verdict.Pair(a, c); p.State != mesh.PairDown {
		t.Fatalf("A-C çifti: %+v", p)
	}
	if id, _, _ := f.st.OpenMeshIncidentData(ctx); id == 0 || id != ev.IncidentID {
		t.Fatalf("açık mesh olayı: %d", id)
	}
	for i := 0; i < 6; i++ {
		f.clock = f.clock.Add(2 * time.Second)
		beat(a, b, c)
		known = f.e.scanProbes(ctx, known)
	}
	if k := f.n.kinds(); len(k) != 2 || k[1] != notify.KindMeshResolved {
		t.Fatalf("düzelme: %v", k)
	}
	if id, _, _ := f.st.OpenMeshIncidentData(ctx); id != 0 {
		t.Fatal("mesh olayı kapanmalı")
	}
}

// 448b: [A,B] | [Main,C] bölünmesinde A ve B rapor gönderemez; Main A-B
// bağını son raporlardan bilir ve yorum "ağ bölündü" olur. Uzun süre önce
// ölmüş bir uçla yeni düşen uç birbirine bağlı sayılmaz.
func TestMeshReportPartitionLastKnown(t *testing.T) {
	f := newFixture(t)
	now := f.clock
	const a, b, c = 1, 2, 3
	cut := now.Add(-60 * time.Second).Unix() // A ve B'nin son görülmesi
	nodes := map[int64]store.Probe{
		a: {ID: a, Name: "A", LastSeenAt: cut},
		b: {ID: b, Name: "B", LastSeenAt: cut},
		c: {ID: c, Name: "C", LastSeenAt: now.Unix()},
	}
	online := map[int64]bool{c: true}
	links := []store.ProbeLink{
		{Src: a, Dst: b, State: store.LinkUp, UpdatedAt: cut},
		{Src: b, Dst: a, State: store.LinkUp, UpdatedAt: cut},
		{Src: a, Dst: c, State: store.LinkUp, UpdatedAt: cut},
		{Src: b, Dst: c, State: store.LinkUp, UpdatedAt: cut},
		{Src: c, Dst: a, State: store.LinkDown, UpdatedAt: now.Unix()},
		{Src: c, Dst: b, State: store.LinkDown, UpdatedAt: now.Unix()},
	}
	v := f.e.meshReport(nodes, online, links, now).Verdict
	if len(v.Findings) != 1 || v.Findings[0].Kind != mesh.KindPartition {
		t.Fatalf("bölünme beklenirdi: %+v", v.Findings)
	}
	if g := v.Findings[0].Groups; len(g) != 2 || len(g[0]) != 2 || len(g[1]) != 2 {
		t.Fatalf("gruplar: %v", g)
	}

	// A bir saat önce öldü, B şimdi düştü: A'nın eski "up" raporu sayılmaz.
	old := now.Add(-time.Hour).Unix()
	nodes[a] = store.Probe{ID: a, Name: "A", LastSeenAt: old}
	links[0].UpdatedAt, links[2].UpdatedAt = old, old
	links[1].State = store.LinkDown // B, ölü A'yı kopuk görüyordu
	v = f.e.meshReport(nodes, online, links, now).Verdict
	for _, fd := range v.Findings {
		if fd.Kind == mesh.KindPartition {
			t.Fatalf("eski rapordan bölünme çıkmamalı: %+v", v.Findings)
		}
	}
}
