package api

import (
	"context"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestMaintNoticesDue(t *testing.T) {
	page := func(id int64, h int, mon int64) store.StatusPage {
		return store.StatusPage{ID: id, MaintRemindHours: h,
			Sections: []store.PageSection{{Monitors: []store.PageMonitor{{ID: mon}}}}}
	}
	created := time.Date(2026, 10, 1, 0, 0, 0, 0, time.UTC).Unix()
	m := store.Maintenance{ID: 7, Title: "DB", Active: true, Strategy: store.MaintOnce, Timezone: "UTC",
		Start: "2026-10-10T02:00", End: "2026-10-10T04:00", MonitorIDs: []int64{1}, CreatedAt: created}
	pages := []store.StatusPage{page(1, 24, 1), page(2, 0, 1), page(3, 24, 99)}
	kinds := func(now time.Time, ms ...store.Maintenance) map[int64][]string {
		out := map[int64][]string{}
		for _, n := range maintNoticesDue(ms, pages, now) {
			out[n.pageID] = append(out[n.pageID], n.item.kind)
			if n.maintID != 7 || n.occStart != time.Date(2026, 10, 10, 2, 0, 0, 0, time.UTC).Unix() {
				t.Fatalf("kimlik yanlış: %+v", n)
			}
		}
		return out
	}
	at := func(d, h, min int) time.Time { return time.Date(2026, 10, d, h, min, 0, 0, time.UTC) }

	if got := kinds(at(9, 1, 0), m); len(got) != 0 {
		t.Fatalf("hatırlatma erken: %v", got)
	}
	got := kinds(at(9, 2, 30), m)
	if len(got) != 1 || len(got[1]) != 1 || got[1][0] != "maint_remind" {
		t.Fatalf("24 sa hatırlatma: %v", got)
	}
	got = kinds(at(10, 2, 5), m)
	if len(got) != 2 || got[1][0] != "maint_start" || got[2][0] != "maint_start" {
		t.Fatalf("başladı (hatırlatması kapalı sayfa da alır): %v", got)
	}
	if got := kinds(at(10, 3, 0), m); len(got) != 0 {
		t.Fatalf("bakım ortasında ileti: %v", got)
	}
	got = kinds(at(10, 4, 1), m)
	if len(got) != 2 || got[1][0] != "maint_end" {
		t.Fatalf("bitti: %v", got)
	}
	if got := kinds(at(10, 5, 0), m); len(got) != 0 {
		t.Fatalf("geç bitti iletisi: %v", got)
	}
	// Hatırlatma anından sonra oluşturulan bakım: oluşturma iletisi yeter.
	late := m
	late.CreatedAt = at(9, 12, 0).Unix()
	if got := kinds(at(9, 13, 0), late); len(got) != 0 {
		t.Fatalf("geç oluşturulana hatırlatma: %v", got)
	}
	off := m
	off.Active = false
	if got := kinds(at(10, 2, 5), off); len(got) != 0 {
		t.Fatalf("kapalı bakım: %v", got)
	}
}

func TestClaimMaintNotice(t *testing.T) {
	_, srv := setupAdminSrv(t)
	ctx := context.Background()
	m := store.Maintenance{Title: "x", Active: true, Strategy: store.MaintOnce, Timezone: "UTC",
		Start: "2026-10-10T02:00", End: "2026-10-10T04:00", AllMonitors: true}
	if err := srv.store.CreateMaintenance(ctx, &m); err != nil {
		t.Fatal(err)
	}
	p := store.StatusPage{Slug: "a", Title: "A"}
	if err := srv.store.CreatePage(ctx, &p); err != nil {
		t.Fatal(err)
	}
	for i, want := range []bool{true, false} {
		ok, err := srv.store.ClaimMaintNotice(ctx, m.ID, 100, "maint_start", p.ID, 1)
		if err != nil || ok != want {
			t.Fatalf("%d: ok=%v err=%v", i, ok, err)
		}
	}
	if ok, _ := srv.store.ClaimMaintNotice(ctx, m.ID, 100, "maint_end", p.ID, 1); !ok {
		t.Fatal("farklı tür alınamadı")
	}
}
