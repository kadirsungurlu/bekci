package servers

import (
	"fmt"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Zaman çizelgesi: arayüz bağlantısı düştü / geldi, bağlantı hızı değişti (ÜRÜN-130).
const (
	EventNetLinkDown  = "net_link_down"
	EventNetLinkUp    = "net_link_up"
	EventNetLinkSpeed = "net_link_speed"
)

// LinkFilterValid kural süzgecinde arayüz adı (eth0, eno1, bond0, enp3s0f1).
func LinkFilterValid(f string) bool {
	if f == "" || len(f) > 15 {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '_', r == '-':
		default:
			return false
		}
	}
	return true
}

// downLinks süzgece uyan bağlantısız arayüzlerin adları (süzgeç boşsa hepsi).
func downLinks(list []metrics.NetLink, filter string) []string {
	var out []string
	for _, l := range list {
		if !l.Up && (filter == "" || l.Name == filter) {
			out = append(out, l.Name)
		}
	}
	return out
}

// linkChanges iki örnek arasında bağlantısı düşen, gelen ve hızı değişen
// arayüzler. Önceki örnek bilinmiyorsa (açılış, eski ajan) olay üretilmez;
// kaybolan arayüz (yönetimsel kapatıldı, söküldü) olay üretmez. Hız değişimi
// yalnız iki ucu da bilinen (0'dan büyük) hızlarda yazılır.
func linkChanges(id int64, prev, next point, t int64) []store.TimelineEvent {
	if !prev.hasLinks || !next.hasLinks {
		return nil
	}
	was := make(map[string]metrics.NetLink, len(prev.links))
	for _, l := range prev.links {
		was[l.Name] = l
	}
	var out []store.TimelineEvent
	for _, l := range next.links {
		old, seen := was[l.Name]
		if !seen {
			continue
		}
		switch {
		case old.Up && !l.Up:
			out = append(out, timelineEvent(id, t, EventNetLinkDown, l.Name, store.EventError, nil))
		case !old.Up && l.Up:
			out = append(out, timelineEvent(id, t, EventNetLinkUp, l.Name, store.EventInfo, speedData(0, l.SpeedMbps)))
		case old.Up && l.Up && old.SpeedMbps > 0 && l.SpeedMbps > 0 && old.SpeedMbps != l.SpeedMbps:
			level := store.EventInfo
			if l.SpeedMbps < old.SpeedMbps {
				level = store.EventWarning
			}
			out = append(out, timelineEvent(id, t, EventNetLinkSpeed, l.Name, level, speedData(old.SpeedMbps, l.SpeedMbps)))
		}
	}
	return out
}

func speedData(from, to int) map[string]any {
	if to <= 0 {
		return nil
	}
	d := map[string]any{"to": to, "detail": fmt.Sprintf("%d Mbit/s", to)}
	if from > 0 {
		d["from"] = from
		d["detail"] = fmt.Sprintf("%d -> %d Mbit/s", from, to)
	}
	return d
}
