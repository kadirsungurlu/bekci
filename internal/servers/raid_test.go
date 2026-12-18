package servers

import (
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestRaidFilterValid(t *testing.T) {
	for _, f := range []string{"md0", "md/root", "rpool", "data-1"} {
		if !RaidFilterValid(f) {
			t.Errorf("geçerli olmalı: %q", f)
		}
	}
	for _, f := range []string{"", "a b", "md*", strings.Repeat("a", 65)} {
		if RaidFilterValid(f) {
			t.Errorf("geçersiz olmalı: %q", f)
		}
	}
}

// ÜRÜN-116: RAID/ZFS kuralı (süzgeçli ve süzgeçsiz), eski ajan, çizelge.
func TestRaidRule(t *testing.T) {
	e := newTestEnv(t)
	e.send(cpu(1))
	e.notif.take()
	if a, ok := e.rules()[MetricRaid]; !ok || !a.Active || a.Threshold != 1 || a.Minutes != 2 {
		t.Fatalf("raid varsayılanı (1, 2 dk, etkin) yok: %+v", a)
	}
	e.setRules([]store.ServerAlert{
		{Metric: MetricRaid, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricRaid, Mount: "rpool", Threshold: 1, Minutes: 1, Active: true},
	})
	with := func(arr ...metrics.RaidArray) metrics.Stats {
		st := cpu(1)
		r := append([]metrics.RaidArray{}, arr...)
		st.Raid = &r
		return st
	}
	md := func(state string) metrics.RaidArray {
		return metrics.RaidArray{Name: "md1", Kind: "md", State: state, Detail: "raid1 [2/1] [U_]"}
	}
	zfs := func(state string) metrics.RaidArray {
		return metrics.RaidArray{Name: "rpool", Kind: "zfs", State: state}
	}
	e.send(cpu(1))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("eski ajanda bildirim olmamalı: %+v", evs)
	}
	e.send(with(md(metrics.RaidOK), zfs(metrics.RaidOK)))
	e.send(with(md(metrics.RaidResync), zfs(metrics.RaidOK)))
	if evs := e.notif.take(); len(evs) != 0 {
		t.Fatalf("sağlıklı/eşlemede bildirim: %+v", evs)
	}
	e.send(with(md(metrics.RaidDegraded), zfs(metrics.RaidOK)))
	evs := e.notif.take()
	if len(evs) != 1 || evs[0].Kind != notify.KindServerAlert || evs[0].Mount != "md1" || evs[0].Value != 1 {
		t.Fatalf("süzgeçsiz kural md1 ile açılmalı: %+v", evs)
	}
	e.send(with(md(metrics.RaidRecovering), zfs(metrics.RaidDegraded)))
	evs = e.notif.take()
	if len(evs) != 1 || evs[0].Mount != "rpool" {
		t.Fatalf("rpool süzgeçli kural açılmalı: %+v", evs)
	}
	e.send(with(md(metrics.RaidOK), zfs(metrics.RaidOK)))
	evs = e.notif.take()
	if len(evs) != 2 || evs[0].Kind != notify.KindServerResolved || evs[1].Kind != notify.KindServerResolved {
		t.Fatalf("iki kural da kapanmalı: %v", kinds(evs))
	}
	tl := e.timelineKinds(EventRaidDegraded, EventRaidRecovered)
	var got []string
	for _, ev := range tl {
		got = append(got, ev.Kind+":"+ev.Subject)
	}
	j := strings.Join(got, " ")
	if len(tl) != 4 || !strings.Contains(j, "raid_degraded:md1") || !strings.Contains(j, "raid_degraded:rpool") || !strings.Contains(j, "raid_recovered:md1") || !strings.Contains(j, "raid_recovered:rpool") {
		t.Fatalf("çizelge: %v", got)
	}
}
