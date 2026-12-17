package api

import (
	"fmt"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Olay istatistikleri: MTTA/MTTR ortalamaları, açık sayısı, en çok olay
// çıkaran izleyiciler, izleyici kısıtı ve varsayılan 30 günlük pencere.
func TestIncidentStatsAPI(t *testing.T) {
	admin, srv := setupAdminSrv(t)
	a := admin.push("Yedek işi")
	b := admin.push("Gece betiği")
	admin.mustDo("GET", "/api/push/"+a.PushToken+"?status=down&msg=x", nil, nil, 200)
	admin.mustDo("GET", "/api/push/"+b.PushToken+"?status=down&msg=y", nil, nil, 200)
	var list []store.Incident
	waitFor(t, "iki olay", func() bool {
		admin.mustDo("GET", "/api/incidents?open=1", nil, &list, 200)
		return len(list) == 2
	})
	var ia, ib store.Incident
	for _, in := range list {
		if in.MonitorID == a.ID {
			ia = in
		} else {
			ib = in
		}
	}
	admin.mustDo("POST", fmt.Sprintf("/api/incidents/%d/ack", ia.ID), map[string]string{"note": ""}, nil, 200)
	admin.mustDo("GET", "/api/push/"+a.PushToken+"?status=up", nil, nil, 200)
	waitFor(t, "a kapandı", func() bool {
		admin.mustDo("GET", "/api/incidents?open=1", nil, &list, 200)
		return len(list) == 1
	})
	// Süreleri sabitle: a 600 sn sonra onaylandı, 1800 sn sonra kapandı; b 120 sn sonra onaylandı, açık.
	now := time.Now().Unix()
	for _, q := range []string{
		fmt.Sprintf("UPDATE incidents SET started_at = %d, acked_at = %d, resolved_at = %d WHERE id = %d", now-3600, now-3000, now-1800, ia.ID),
		fmt.Sprintf("UPDATE incidents SET started_at = %d, acked_at = %d WHERE id = %d", now-1000, now-880, ib.ID),
	} {
		if _, err := srv.store.SQLDB().Exec(q); err != nil {
			t.Fatal(err)
		}
	}
	type resp struct {
		Stats store.IncidentStats `json:"stats"`
		From  int64               `json:"from"`
	}
	var out resp
	admin.mustDo("GET", "/api/incidents/stats", nil, &out, 200)
	st := out.Stats
	if st.Total != 2 || st.Open != 1 || st.Acked != 2 || st.Resolved != 1 {
		t.Fatalf("sayılar: %+v", st)
	}
	if st.MTTASec != 360 || st.MTTRSec != 1800 {
		t.Fatalf("MTTA/MTTR: %+v", st)
	}
	if len(st.Top) != 2 || out.From < now-31*86400 || out.From > now-29*86400 {
		t.Fatalf("top/pencere: %+v from=%d", st.Top, out.From)
	}
	for _, tp := range st.Top {
		if tp.MonitorID == a.ID && (tp.Name != "Yedek işi" || tp.DownSec != 1800) {
			t.Fatalf("a satırı: %+v", tp)
		}
	}
	// Süzgeç: monitor_id ve geçersiz tür.
	admin.mustDo("GET", fmt.Sprintf("/api/incidents/stats?monitor_id=%d", b.ID), nil, &out, 200)
	if out.Stats.Total != 1 || out.Stats.MTTRSec != 0 || out.Stats.MTTASec != 120 {
		t.Fatalf("b süzgeci: %+v", out.Stats)
	}
	admin.mustDo("GET", "/api/incidents/stats?kind=yok", nil, nil, 400)
	// Pencere dışı: 40 gün önce başlayan olay varsayılan pencereye girmez.
	if _, err := srv.store.SQLDB().Exec(fmt.Sprintf("UPDATE incidents SET started_at = %d WHERE id = %d", now-40*86400, ia.ID)); err != nil {
		t.Fatal(err)
	}
	admin.mustDo("GET", "/api/incidents/stats", nil, &out, 200)
	if out.Stats.Total != 1 {
		t.Fatalf("pencere: %+v", out.Stats)
	}
	// Yalnız b'yi gören izleyici a'yı saymaz.
	viewer, _ := admin.newUser("musteri", "viewer", []int64{b.ID})
	viewer.mustDo("GET", fmt.Sprintf("/api/incidents/stats?from=%d", now-50*86400), nil, &out, 200)
	if out.Stats.Total != 1 || len(out.Stats.Top) != 1 || out.Stats.Top[0].MonitorID != b.ID {
		t.Fatalf("görünürlük: %+v", out.Stats)
	}
}
