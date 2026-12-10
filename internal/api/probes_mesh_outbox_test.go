package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
	"github.com/kadirsungurlu/bekci/internal/probe"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// 446: POST /api/probe/mesh/outbox yalnız ajan belirteciyle; bozuk gövde 400.
func TestProbeMeshOutbox(t *testing.T) {
	f := newFeatureEnv(t)
	a := f.newProbe("A")
	body := probe.MeshOutboxBody{Items: []probe.MeshOutboxItem{
		{SentAt: time.Now().Add(-time.Minute).Unix(), Channels: 1},
		{SentAt: time.Now().Add(time.Hour).Unix(), Channels: 1}, // gelecek: atılır
	}}
	if code, _, b := f.rawReq("POST", "/api/probe/mesh/outbox", bearer(a.Token), body); code != 204 {
		t.Fatalf("outbox: %d %s", code, b)
	}
	if code, _, _ := f.rawReq("POST", "/api/probe/mesh/outbox", nil, body); code != 401 && code != 403 {
		t.Fatalf("belirteçsiz: %d", code)
	}
	if code, _, _ := f.rawReq("POST", "/api/probe/mesh/outbox", bearer(a.Token), "bozuk"); code != 400 {
		t.Fatalf("bozuk gövde: %d", code)
	}
}

// GUV-O2: yedek bildirici olmayan ajan kuyruk yükleyemez.
func TestProbeMeshOutboxFallbackOnly(t *testing.T) {
	f := newFeatureEnv(t)
	b := f.newProbe("B")
	if err := f.st.SetProbeMesh(context.Background(), b.Probe.ID, store.ProbeMesh{FallbackNotifier: false}); err != nil {
		t.Fatal(err)
	}
	body := probe.MeshOutboxBody{Items: []probe.MeshOutboxItem{{SentAt: time.Now().Unix(), Channels: 1}}}
	if code, _, _ := f.rawReq("POST", "/api/probe/mesh/outbox", bearer(b.Token), body); code != 403 {
		t.Fatalf("işaretsiz ajan: %d, 403 bekleniyordu", code)
	}
}

// GUV-O2: yorum türü ve durumlar izin listesinde, ad ve sayılar sınırlı.
func TestMeshReportValid(t *testing.T) {
	ok := mesh.Report{Verdict: mesh.Verdict{
		Nodes:    []int64{0, 1, 2},
		Pairs:    []mesh.Pair{{A: 1, B: 2, State: mesh.PairDown, AB: mesh.StateDown, BA: mesh.StateUnknown}},
		Findings: []mesh.Finding{{Kind: mesh.KindLink, Nodes: []int64{1, 2}}},
	}, Names: mesh.Names{1: "A", 2: "B"}}
	if !meshReportValid(ok) || !meshReportValid(mesh.Report{}) {
		t.Fatal("geçerli yorum reddedildi")
	}
	bad := map[string]func(r *mesh.Report){
		"tür":     func(r *mesh.Report) { r.Verdict.Findings[0].Kind = "<script>" },
		"çift":    func(r *mesh.Report) { r.Verdict.Pairs[0].State = "x" },
		"yön":     func(r *mesh.Report) { r.Verdict.Pairs[0].AB = "x" },
		"uzun ad": func(r *mesh.Report) { r.Names[1] = strings.Repeat("a", meshReportMaxName+1) },
		"satır":   func(r *mesh.Report) { r.Names[1] = "a\nb" },
		"ad sayısı": func(r *mesh.Report) {
			for i := int64(0); i <= meshReportMaxNodes; i++ {
				r.Names[i+10] = "n"
			}
		},
		"yorum sayısı": func(r *mesh.Report) {
			for i := 0; i < meshReportMaxFindings; i++ {
				r.Verdict.Findings = append(r.Verdict.Findings, mesh.Finding{Kind: mesh.KindNode})
			}
		},
	}
	for name, mut := range bad {
		r := mesh.Report{Verdict: mesh.Verdict{
			Pairs:    append([]mesh.Pair(nil), ok.Verdict.Pairs...),
			Findings: append([]mesh.Finding(nil), ok.Verdict.Findings...),
		}, Names: mesh.Names{1: "A"}}
		mut(&r)
		if meshReportValid(r) {
			t.Errorf("%s: kabul edilmemeliydi", name)
		}
	}
}
