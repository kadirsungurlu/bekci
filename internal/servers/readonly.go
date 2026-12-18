package servers

import (
	"slices"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Zaman çizelgesi: bölüm salt okunura düştü / yeniden yazılabilir (ÜRÜN-134).
const (
	EventFSReadOnly  = "fs_readonly"
	EventFSReadWrite = "fs_readwrite"
)

// roOf süzgece uyan salt okunur bölümler.
func roOf(list []string, filter string) []string {
	if filter == "" {
		return list
	}
	if slices.Contains(list, filter) {
		return []string{filter}
	}
	return nil
}

// roChanges iki örnek arasında salt okunura düşen ve düzelen bölümler.
// Önceki örnek bilinmiyorsa olay üretilmez; listeden çıkan bölüm ancak hâlâ
// rw bağlıysa düzelmiş sayılır (sökülen bölüm düzelme değildir).
func roChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasRO || !next.hasRO {
		return nil
	}
	var out []store.TimelineEvent
	for _, m := range next.roMounts {
		if !slices.Contains(prev.roMounts, m) {
			out = append(out, timelineEvent(id, t, EventFSReadOnly, m, store.EventError, nil))
		}
	}
	for _, m := range prev.roMounts {
		if !slices.Contains(next.roMounts, m) && hasMount(next, m) {
			out = append(out, timelineEvent(id, t, EventFSReadWrite, m, store.EventInfo, nil))
		}
	}
	return out
}

func hasMount(p point, m string) bool {
	_, ok := p.disks[m]
	return ok
}
