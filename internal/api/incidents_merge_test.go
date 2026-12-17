package api

import (
	"fmt"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Olay birleştirme (ÜRÜN-72): birleştir, onay yayılımı, ayır, kural reddi.
func TestIncidentMergeAPI(t *testing.T) {
	admin := setupAdmin(t)
	var mons []monitorView
	for _, n := range []string{"A", "B", "C", "D"} {
		m := admin.push("İş " + n)
		admin.mustDo("GET", "/api/push/"+m.PushToken+"?status=down&msg=hata", nil, nil, 200)
		mons = append(mons, m)
	}
	byMon := map[int64]store.Incident{}
	waitFor(t, "4 olay açıldı", func() bool {
		var list []store.Incident
		admin.mustDo("GET", "/api/incidents?open=1", nil, &list, 200)
		for _, inc := range list {
			byMon[inc.MonitorID] = inc
		}
		return len(byMon) == 4
	})
	p, a, b, c := byMon[mons[0].ID], byMon[mons[1].ID], byMon[mons[2].ID], byMon[mons[3].ID]

	viewer, _ := admin.newUser("izleyici", "viewer", nil)
	editor, _ := admin.newUser("editor", "editor", nil)
	body := map[string]any{"parent_id": p.ID, "ids": []int64{a.ID, b.ID}}
	viewer.mustDo("POST", "/api/incidents/merge", body, nil, 403)

	// Ebeveyn önce onaylı: birleştirmede açık çocuklara kopyalanır.
	editor.mustDo("POST", fmt.Sprintf("/api/incidents/%d/ack", p.ID), map[string]string{"note": "ağ"}, nil, 200)
	editor.mustDo("POST", "/api/incidents/merge", body, nil, 200)
	var kids []store.Incident
	viewer.mustDo("GET", fmt.Sprintf("/api/incidents/%d/children", p.ID), nil, &kids, 200)
	if len(kids) != 2 {
		t.Fatalf("2 çocuk bekleniyordu: %+v", kids)
	}
	for _, k := range kids {
		if k.ParentID != p.ID || k.AckedAt == 0 {
			t.Fatalf("çocuk bağlı ve onaylı olmalı: %+v", k)
		}
	}
	// Aynı isteği tekrar: zaten bağlı olanlar atlanır.
	editor.mustDo("POST", "/api/incidents/merge", body, nil, 200)

	// Katlanmış liste (ÜRÜN-72d): çocuklar sayfaya girmez, ana olayda sayılır;
	// ana olay süzgece takılırsa (başka monitör) çocuk tek başına görünür.
	var folded []store.Incident
	viewer.mustDo("GET", "/api/incidents?open=1&fold=1&offset=0&limit=10", nil, &folded, 200)
	if len(folded) != 2 {
		t.Fatalf("katlanmış listede 2 olay bekleniyordu: %+v", folded)
	}
	for _, in := range folded {
		if want := map[bool]int{true: 2, false: 0}[in.ID == p.ID]; in.ChildCount != want || in.ParentID != 0 {
			t.Fatalf("olay %d: child_count %d, beklenen %d", in.ID, in.ChildCount, want)
		}
	}
	viewer.mustDo("GET", fmt.Sprintf("/api/incidents?fold=1&offset=0&monitor_id=%d", mons[1].ID), nil, &folded, 200)
	if len(folded) != 1 || folded[0].ID != a.ID {
		t.Fatalf("ana olayı süzgece uymayan çocuk görünmeliydi: %+v", folded)
	}

	// Kural reddi: kendisi, zincir (çocuk ebeveyn olamaz, ebeveyn çocuk olamaz), yok.
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": p.ID, "ids": []int64{p.ID}}, nil, 400)
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": a.ID, "ids": []int64{c.ID}}, nil, 400)
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": c.ID, "ids": []int64{p.ID}}, nil, 400)
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": c.ID, "ids": []int64{a.ID}}, nil, 400)
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": p.ID, "ids": []int64{999999}}, nil, 404)
	editor.mustDo("POST", "/api/incidents/merge", map[string]any{"parent_id": p.ID, "ids": []int64{}}, nil, 400)

	// Onay geri alma ve susturma ebeveynden çocuklara yayılır.
	editor.mustDo("DELETE", fmt.Sprintf("/api/incidents/%d/ack", p.ID), nil, nil, 200)
	editor.mustDo("POST", fmt.Sprintf("/api/incidents/%d/snooze", p.ID), map[string]int{"minutes": 30}, nil, 200)
	viewer.mustDo("GET", fmt.Sprintf("/api/incidents/%d/children", p.ID), nil, &kids, 200)
	for _, k := range kids {
		var fresh store.Incident
		for _, x := range kids {
			if x.ID == k.ID {
				fresh = x
			}
		}
		if fresh.AckedAt != 0 || fresh.SnoozedUntil == 0 {
			t.Fatalf("çocuk onaysız + susturulmuş olmalı: %+v", fresh)
		}
	}

	// Ayır: bağ kalkar, susturma kalır; bağlı olmayanı ayırmak 400.
	var out store.Incident
	editor.mustDo("POST", fmt.Sprintf("/api/incidents/%d/unmerge", a.ID), nil, &out, 200)
	if out.ParentID != 0 || out.SnoozedUntil == 0 {
		t.Fatalf("ayrılan olay: %+v", out)
	}
	editor.mustDo("POST", fmt.Sprintf("/api/incidents/%d/unmerge", a.ID), nil, nil, 400)
	viewer.mustDo("GET", fmt.Sprintf("/api/incidents/%d/children", p.ID), nil, &kids, 200)
	if len(kids) != 1 || kids[0].ID != b.ID {
		t.Fatalf("tek çocuk kalmalı: %+v", kids)
	}

	var detail incidentResp
	admin.mustDo("GET", fmt.Sprintf("/api/incidents/%d", b.ID), nil, &detail, 200)
	if !detail.has(store.EventMerged) || detail.Incident.ParentID != p.ID {
		t.Fatalf("çocuk geçmişi/bağı: %v %+v", detail.kinds(), detail.Incident)
	}

	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit?action=incident.", nil, &audit, 200)
	seen := map[string]bool{}
	for _, e := range audit {
		seen[e.Action] = true
	}
	if !seen["incident.merge"] || !seen["incident.unmerge"] {
		t.Fatalf("işlem kaydı: %v", seen)
	}
}
