package probe

import (
	"slices"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
)

func TestMeshViewCodec(t *testing.T) {
	links := []MeshLinkReport{{Peer: 2, State: "up"}, {Peer: 9, State: "down"}, {Peer: 7, State: "x"}}
	main, got, err := decodeMeshView(encodeMeshView("down", links))
	if err != nil || main != "down" || len(got) != 3 || got[0] != (MeshLinkReport{Peer: 2, State: "up"}) ||
		got[1].State != "down" || got[2].State != "unknown" {
		t.Fatalf("gidiş-dönüş: %v %+v %v", main, got, err)
	}
	for _, bad := range [][]byte{nil, {2, 0, 0, 0}, {1, 0, 0, 2, 1}} {
		if _, _, err := decodeMeshView(bad); err == nil {
			t.Fatalf("bozuk yük kabul edildi: %v", bad)
		}
	}
	big := make([]MeshLinkReport, 500)
	b := encodeMeshView("up", big)
	if len(b)+meshHeaderLen+meshMacLen > meshMaxBody {
		t.Fatalf("yük çerçeveye sığmıyor: %d", len(b))
	}
}

// [A,B] | [Main,C]: A (1) lider, B (2) taze eş, C (3) kopmadan önce Main'e up
// bildirmişti. Yalnız kendi bağlarıyla yorum bölünme değil; görünümlerle bölünme.
func TestMeshFallbackReportPartition(t *testing.T) {
	peers := []MeshPeer{{ID: 2, Name: "B"}, {ID: 3, Name: "C"}}
	links := []MeshLinkReport{{Peer: 2, State: "up"}, {Peer: 3, State: "down"}}
	now := time.Now()
	views := map[int64]MeshPeerView{
		2: {Main: "down", Links: []MeshLinkReport{{Peer: 1, State: "up"}, {Peer: 3, State: "down"}}, At: now, Fresh: true},
		// C'nin bayat görünümü: A/B'ye up dediği kenarlar alınmamalı, C -> Main alınmalı.
		3: {Main: "up", Links: []MeshLinkReport{{Peer: 1, State: "up"}, {Peer: 2, State: "up"}}, At: now.Add(-time.Minute)},
	}
	kinds := func(v mesh.Verdict) []string {
		var k []string
		for _, f := range v.Findings {
			k = append(k, f.Kind)
		}
		return k
	}
	if k := kinds(MeshFallbackReport(1, "A", "Main", peers, links, nil).Verdict); slices.Contains(k, mesh.KindPartition) {
		t.Fatalf("görünümsüz bölünme beklenmiyordu: %v", k)
	}
	v := MeshFallbackReport(1, "A", "Main", peers, links, views).Verdict
	if len(v.Findings) != 1 || v.Findings[0].Kind != mesh.KindPartition {
		t.Fatalf("bulgular: %+v", v.Findings)
	}
	g := v.Findings[0].Groups
	if len(g) != 2 || !slices.Equal(g[0], []int64{0, 3}) || !slices.Equal(g[1], []int64{1, 2}) {
		t.Fatalf("gruplar: %v", g)
	}
	// Tek düğüm sorunu (C kapalı, B taze, C'nin görünümü yok): bölünme değil, düğüm.
	v = MeshFallbackReport(1, "A", "Main", peers, links, map[int64]MeshPeerView{2: views[2]}).Verdict
	if slices.Contains(kinds(v), mesh.KindPartition) {
		t.Fatalf("C görünümsüzken bölünme: %+v", v.Findings)
	}
}

func TestMainViewsAgree(t *testing.T) {
	if !MainViewsAgree(nil) || !MainViewsAgree(map[int64]MeshPeerView{2: {Main: "up"}, 3: {Main: "down", Fresh: true}}) {
		t.Fatal("bayat 'up' ya da 'down' anlaşmayı bozmamalı")
	}
	if MainViewsAgree(map[int64]MeshPeerView{2: {Main: "up", Fresh: true}}) {
		t.Fatal("taze 'up' anlaşma sayılmamalı")
	}
}

// Görünüm gerçek TCP ping yüküyle karşıya geçer.
func TestMeshViewOverPing(t *testing.T) {
	a, b := meshPair(t, true, true)
	a.SetMainState("down")
	waitUp(t, b, 1)
	waitMesh(t, "görünüm", func() bool {
		v, ok := b.PeerViews()[1]
		return ok && v.Fresh && v.Main == "down" && len(v.Links) == 1 && v.Links[0].Peer == 2 && v.Links[0].State == "up"
	})
}
