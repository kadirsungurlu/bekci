package notify

import (
	"context"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Toplu kesinti özeti (ÜRÜN-46, docs/TOPLU-KESINTI-46.md).
//
// group_sec > 0 olan kanalda monitör kesinti (down) ve düzelme (up)
// bildirimleri kural hattının sonunda (gecikme ve sessiz saatten sonra,
// gönderimden hemen önce) kanal + tür başına biriktirilir. İlk bildirim
// pencereyi açar; pencere bitince tek bildirim kaldıysa olduğu gibi, birden
// çoksa tek özet ileti gider. Her olayın işlem geçmişine ve teslimat
// tablosuna ayrı ayrı yazılır (eşleştirme ve eskalasyon bozulmaz).
// Biriktirme bellekte: panel kapanırken bekleyenler hemen gönderilir.

// maxGroupSec kanal başına en uzun biriktirme penceresi (saniye).
const maxGroupSec = 600

// maxGroupLines özet iletisinde adı yazılan en çok monitör sayısı.
const maxGroupLines = 20

type groupKey struct {
	ch   int64
	kind string
}

type groupItem struct {
	ev      Event
	queueID int64
	now     time.Time
}

type groupBatch struct {
	ch    store.Notification
	items []groupItem
}

// groupable bildirim özet penceresine girer mi? Yalnız monitör olaylarının
// kesinti/düzelme bildirimleri; eskalasyon, örnek, yönlendirilen (nöbet)
// kanallar ve sunucu olayları hemen gider.
func (d *Dispatcher) groupable(ch store.Notification, ev Event, router Router) bool {
	return ch.GroupSec > 0 && router == nil && !ev.Escalated && !ev.Sample &&
		ev.IncidentID != 0 && ev.MonitorID != 0 && ev.ProbeID == 0 &&
		(ev.Kind == KindDown || ev.Kind == KindUp)
}

// groupAdd bildirimi kanalın penceresine ekler; pencere yoksa açar.
func (d *Dispatcher) groupAdd(ch store.Notification, ev Event, queueID int64) {
	key := groupKey{ch.ID, ev.Kind}
	d.groupMu.Lock()
	if d.groups == nil {
		d.groups = map[groupKey]*groupBatch{}
	}
	b := d.groups[key]
	open := b == nil
	if open {
		b = &groupBatch{ch: ch}
		d.groups[key] = b
	}
	b.items = append(b.items, groupItem{ev: ev, queueID: queueID, now: d.now()})
	d.groupMu.Unlock()
	if !open {
		return
	}
	wait := time.Duration(min(ch.GroupSec, maxGroupSec)) * time.Second
	if d.groupWait > 0 {
		wait = d.groupWait
	}
	d.wg.Add(1)
	go func() {
		defer d.wg.Done()
		t := time.NewTimer(wait)
		defer t.Stop()
		select {
		case <-t.C:
		case <-d.stop:
		}
		d.groupMu.Lock()
		b := d.groups[key]
		delete(d.groups, key)
		d.groupMu.Unlock()
		if b != nil {
			d.groupFlush(b)
		}
	}()
}

// groupFlush pencereyi kapatır: tek bildirim olduğu gibi, birden çoğu özet olarak gider.
func (d *Dispatcher) groupFlush(b *groupBatch) {
	ch := b.ch
	if len(b.items) == 1 {
		it := b.items[0]
		d.sendNow(ch, it.ev, it.queueID, nil, it.now)
		return
	}
	sum := groupEvent(b.items)
	evs := make([]Event, len(b.items))
	for i, it := range b.items {
		evs[i] = it.ev
	}
	if d.rateLimited(ch, d.now(), evs...) {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		for _, it := range b.items {
			if it.queueID != 0 {
				d.store.DeleteQueued(ctx, it.queueID)
			}
		}
		return
	}
	attempts, err := d.sendRetry(ch.Type, ch.Config, sum)
	d.noteSend(ch.ID, d.now(), err)
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	for _, it := range b.items {
		ev := it.ev
		if rerr := d.store.RecordDelivery(ctx, ev.IncidentID, ch.ID, ev.Kind, it.now.Unix()); rerr != nil {
			d.log.Error("teslimat kaydı yazılamadı", "olay", ev.IncidentID, "hata", rerr)
		}
		dd := deliveryData{Event: ev.Kind, ChannelID: ch.ID, Channel: ch.Name, Type: ch.Type,
			OK: err == nil, Delayed: ev.Delayed, Grouped: len(b.items)}
		if ev.Delayed {
			dd.Reason = ev.DeferReason
		}
		if attempts > 1 {
			dd.Attempts = attempts
		}
		if err != nil {
			dd.Error = SanitizeSendError(ch.Type, ch.Config, err)
		}
		d.incidentEvent(ev, dd)
		if it.queueID != 0 {
			d.store.DeleteQueued(ctx, it.queueID)
		}
	}
	if err != nil {
		d.log.Warn("özet bildirim gönderilemedi", "kanal", ch.Name, "olay", sum.Kind, "sayi", sum.Group, "hata", err)
		return
	}
	d.log.Info("özet bildirim gönderildi", "kanal", ch.Name, "olay", sum.Kind, "sayi", sum.Group)
}

// groupEvent birikmiş bildirimlerden tek özet olay üretir: Message her
// monitör için bir satır (kesintide neden, düzelmede süre).
func groupEvent(items []groupItem) Event {
	first := items[0].ev
	sum := Event{Kind: first.Kind, Time: first.Time, Lang: first.Lang, Group: len(items),
		Delayed: first.Delayed, DeferReason: first.DeferReason}
	var lines []string
	for i, it := range items {
		if i == maxGroupLines {
			lines = append(lines, i18n.T(sum.Lang, "notify.group.more", len(items)-maxGroupLines))
			break
		}
		ev := it.ev
		line := "- " + ev.MonitorName
		if ev.Kind == KindDown {
			if msg := ev.LocalMessage(); msg != "" {
				line += ": " + msg
			}
		} else if ev.Downtime > 0 {
			line += " (" + ev.Downtime.Round(time.Second).String() + ")"
		}
		lines = append(lines, line)
	}
	sum.Message = strings.Join(lines, "\n")
	sum.MonitorName = sum.Title()
	return sum
}
