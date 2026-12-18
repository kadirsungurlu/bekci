package servers

import (
	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Zaman çizelgesi: SMART sorunu başladı / geçti, yeniden atanmış sektör
// sayısı arttı (ÜRÜN-132).
const (
	EventSmartBad     = "smart_bad"
	EventSmartOK      = "smart_ok"
	EventSmartRealloc = "smart_realloc"
)

// badSmart süzgece uyan sorunlu disklerin adları.
func badSmart(list []metrics.SmartDisk, filter string) []string {
	var out []string
	for _, d := range list {
		if d.Bad() && (filter == "" || d.Name == filter) {
			out = append(out, d.Name)
		}
	}
	return out
}

// smartChanges iki örnek arasında sorunlu olan, düzelen ve yeniden atanmış
// sektörü artan diskler. Önceki örnek bilinmiyorsa olay üretilmez; kaybolan
// disk düzelmiş sayılmaz.
func smartChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasSmart || !next.hasSmart {
		return nil
	}
	was := map[string]metrics.SmartDisk{}
	for _, d := range prev.smart {
		was[d.Name] = d
	}
	var out []store.TimelineEvent
	for _, d := range next.smart {
		p, seen := was[d.Name]
		data := map[string]any{"state": d.State, "detail": d.Detail, "model": d.Model}
		switch {
		case d.Bad() && !(seen && p.Bad()):
			out = append(out, timelineEvent(id, t, EventSmartBad, d.Name, store.EventError, data))
		case !d.Bad() && seen && p.Bad():
			out = append(out, timelineEvent(id, t, EventSmartOK, d.Name, store.EventInfo, data))
		}
		if seen && p.Reallocated != nil && d.Reallocated != nil && *d.Reallocated > *p.Reallocated {
			data := map[string]any{"from": *p.Reallocated, "to": *d.Reallocated, "model": d.Model}
			out = append(out, timelineEvent(id, t, EventSmartRealloc, d.Name, store.EventWarning, data))
		}
	}
	return out
}
