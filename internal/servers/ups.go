package servers

import (
	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// MetricUPS akü modunda ya da aküsü zayıf UPS sayısı (ÜRÜN-139); mount =
// UPS adı süzgeci ("" = herhangi biri).
const MetricUPS = "ups"

// Zaman çizelgesi: UPS aküye geçti / şebekeye döndü.
const (
	EventUPSBattery = "ups_battery"
	EventUPSOnline  = "ups_online"
)

// badUPS süzgece uyan akü modundaki UPS'lerin adları.
func badUPS(list []metrics.UPS, filter string) []string {
	var out []string
	for _, u := range list {
		if u.Bad() && (filter == "" || u.Name == filter) {
			out = append(out, u.Name)
		}
	}
	return out
}

// upsChanges iki örnek arasında aküye geçen ve şebekeye dönen UPS'ler. Önceki
// örnek bilinmiyorsa olay üretilmez; kaybolan UPS dönmüş sayılmaz.
func upsChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasUPS || !next.hasUPS {
		return nil
	}
	was := map[string]bool{}
	for _, u := range prev.ups {
		was[u.Name] = u.Bad()
	}
	var out []store.TimelineEvent
	for _, u := range next.ups {
		bad, seen := was[u.Name]
		data := map[string]any{"status": u.Status, "source": u.Source}
		if u.Charge != nil {
			data["charge"] = *u.Charge
		}
		if u.RuntimeMin != nil {
			data["runtime_min"] = *u.RuntimeMin
		}
		switch {
		case u.Bad() && !bad:
			lvl := store.EventWarning
			if u.LowBattery {
				lvl = store.EventError
			}
			out = append(out, timelineEvent(id, t, EventUPSBattery, u.Name, lvl, data))
		case !u.Bad() && bad && seen:
			out = append(out, timelineEvent(id, t, EventUPSOnline, u.Name, store.EventInfo, data))
		}
	}
	return out
}
