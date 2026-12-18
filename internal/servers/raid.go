package servers

import (
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Zaman çizelgesi: RAID dizisi / ZFS havuzu bozuldu ya da düzeldi (ÜRÜN-116).
const (
	EventRaidDegraded  = "raid_degraded"
	EventRaidRecovered = "raid_recovered"
)

// RaidFilterValid kural süzgecinde dizi/havuz adı (md0, md/root, rpool).
func RaidFilterValid(f string) bool {
	if f == "" || len(f) > 64 {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._:/-", r):
		default:
			return false
		}
	}
	return true
}

// badRaid süzgece uyan bozuk dizilerin adları.
func badRaid(list []metrics.RaidArray, filter string) []string {
	var out []string
	for _, a := range list {
		if a.Bad() && (filter == "" || a.Name == filter) {
			out = append(out, a.Name)
		}
	}
	return out
}

// raidChanges iki örnek arasında bozulan ve düzelen diziler. Önceki örnek
// bilinmiyorsa (açılış, eski ajan) olay üretilmez; kaybolan dizi düzelmiş
// sayılmaz (sökülmüş ya da okunamamış olabilir).
func raidChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasRaid || !next.hasRaid {
		return nil
	}
	was := map[string]bool{}
	for _, a := range prev.raid {
		was[a.Kind+"/"+a.Name] = a.Bad()
	}
	var out []store.TimelineEvent
	for _, a := range next.raid {
		bad, seen := was[a.Kind+"/"+a.Name]
		data := map[string]any{"kind": a.Kind, "state": a.State, "detail": a.Detail}
		switch {
		case a.Bad() && !bad:
			out = append(out, timelineEvent(id, t, EventRaidDegraded, a.Name, store.EventError, data))
		case !a.Bad() && bad && seen:
			out = append(out, timelineEvent(id, t, EventRaidRecovered, a.Name, store.EventInfo, data))
		}
	}
	return out
}

// Zaman çizelgesi: konteyner healthcheck'i sağlıksız oldu / düzeldi (ÜRÜN-129).
const (
	EventContainerUnhealthy = "container_unhealthy"
	EventContainerHealthy   = "container_healthy"
)

// healthChanges iki örnek arasında sağlıksız olan ve düzelen konteynerler.
// Önceki örnek bilinmiyorsa ya da Docker'a erişilemiyorsa olay üretilmez;
// duran ya da kaybolan konteyner "düzeldi" sayılmaz (durma ayrı olaydır).
func healthChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.docker || !next.docker || prev.containers == nil {
		return nil
	}
	was := map[string]bool{}
	for _, n := range prev.unhealthy {
		was[n] = true
	}
	now := map[string]bool{}
	var out []store.TimelineEvent
	for _, n := range next.unhealthy {
		now[n] = true
		if !was[n] {
			out = append(out, timelineEvent(id, t, EventContainerUnhealthy, n, store.EventError, nil))
		}
	}
	for _, n := range prev.unhealthy {
		if !now[n] && next.containers[n] == "running" {
			out = append(out, timelineEvent(id, t, EventContainerHealthy, n, store.EventInfo, nil))
		}
	}
	return out
}
