package api

import (
	"context"
	"strconv"
	"time"

	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Abonelere bakım hatırlatması (ÜRÜN-68): zamanlanmış bakımın her tekrarı
// için başlamadan önce (sayfa ayarı maint_remind_hours) hatırlatma, başlayınca
// ve bitince ileti. Abone bildirimleriyle aynı birleştirme yolundan
// (subEnqueue -> e-posta + webhook) gider; tekil gönderim maint_notices ile.
// Elle başlatılan bakım (strateji manual) tekrar içermez, yalnız oluşturma
// bildirimi gider.

const (
	maintNoticeEvery = time.Minute
	// maintNoticeLate başladı/bitti iletisinin en çok ne kadar geç gidebileceği
	// (panel kapalıyken kaçan iletiler saatler sonra gönderilmez).
	maintNoticeLate = 15 * time.Minute
)

func init() {
	backgroundTasks = append(backgroundTasks, func(s *Server, ctx context.Context, _ string) { s.maintNoticeLoop(ctx) })
}

func (s *Server) maintNoticeLoop(ctx context.Context) {
	t := time.NewTicker(maintNoticeEvery)
	defer t.Stop()
	n := 0
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		now := s.now()
		s.maintNoticeTick(ctx, now)
		if n++; n%1440 == 0 {
			_ = s.store.PruneMaintNotices(ctx, now.Add(-30*24*time.Hour).Unix())
		}
	}
}

type maintNotice struct {
	pageID, maintID, occStart int64
	item                      subItem
}

// maintNoticesDue now anında gönderilmesi gereken iletiler (saf: tekil
// gönderim denetimi çağıranda).
func maintNoticesDue(ms []store.Maintenance, pages []store.StatusPage, now time.Time) []maintNotice {
	maxH := 0
	for _, p := range pages {
		maxH = max(maxH, p.MaintRemindHours)
	}
	var out []maintNotice
	for _, m := range ms {
		if !m.Active {
			continue
		}
		targets := m.Targets()
		if !m.AllMonitors && len(targets) == 0 {
			continue
		}
		var hit []store.StatusPage
		for _, p := range pages {
			for _, id := range p.MonitorIDs() {
				if m.AllMonitors || containsID(targets, id) {
					hit = append(hit, p)
					break
				}
			}
		}
		if len(hit) == 0 {
			continue
		}
		occs := maintenance.Occurrences(m, now.Add(-maintNoticeLate), now.Add(time.Duration(maxH)*time.Hour+time.Minute), 50)
		for _, o := range occs {
			start, end := time.Unix(o[0], 0), time.Unix(o[1], 0)
			key := "mt:" + strconv.FormatInt(m.ID, 10) + ":" + strconv.FormatInt(o[0], 10)
			for _, p := range hit {
				add := func(kind string, at time.Time) {
					out = append(out, maintNotice{pageID: p.ID, maintID: m.ID, occStart: o[0], item: subItem{key: key, kind: kind, name: m.Title, at: at}})
				}
				if h := p.MaintRemindHours; h > 0 {
					remindAt := start.Add(-time.Duration(h) * time.Hour)
					// Hatırlatma anından sonra oluşturulan bakım zaten "yeni bakım"
					// iletisiyle duyuruldu.
					if !now.Before(remindAt) && now.Before(start) && m.CreatedAt <= remindAt.Unix() {
						add("maint_remind", start)
					}
				}
				if !now.Before(start) && now.Before(end) && now.Sub(start) < maintNoticeLate && m.CreatedAt < start.Unix() {
					add("maint_start", start)
				}
				if !now.Before(end) && now.Sub(end) < maintNoticeLate {
					add("maint_end", end)
				}
			}
		}
	}
	return out
}

// maintNoticeTick zamanı gelen iletileri bir kez kuyruğa koyar.
func (s *Server) maintNoticeTick(ctx context.Context, now time.Time) {
	ms, err := s.store.ListMaintenance(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("bakım hatırlatması: bakımlar okunamadı", "hata", err)
		}
		return
	}
	all, err := s.store.ListPages(ctx)
	if err != nil {
		return
	}
	var pages []store.StatusPage
	for _, p := range all {
		if s.subActive(ctx, p) {
			pages = append(pages, p)
		}
	}
	if len(pages) == 0 {
		return
	}
	for _, n := range maintNoticesDue(ms, pages, now) {
		ok, err := s.store.ClaimMaintNotice(ctx, n.maintID, n.occStart, n.item.kind, n.pageID, now.Unix())
		if err != nil {
			s.log.Error("bakım hatırlatması kaydedilemedi", "hata", err)
			continue
		}
		if ok {
			s.subEnqueue(n.pageID, n.item)
		}
	}
}
