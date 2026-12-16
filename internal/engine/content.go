package engine

import (
	"context"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Sayfa içeriği değişti (ÜRÜN-26) -------------------------------------------------------

// contentStep son içerik özetini kayıtlı özetle karşılaştırır. İlk özet ya da
// seçim kipi değiştiyse taban sessizce yazılır; özet değiştiyse bir kez
// bildirim gider (bakımda bildirim yok, taban yine güncellenir). Monitör
// durumu etkilenmez.
func (r *runner) contentStep(ctx context.Context, now time.Time, c *check.ContentSum, inMaint bool) {
	if r.content == nil {
		prev, err := r.e.store.MonitorContent(ctx, r.m.ID)
		if err != nil {
			r.e.log.Error("içerik özeti okunamadı", "monitor", r.m.Name, "hata", err)
			return
		}
		r.content = prev
	}
	prev := r.content
	if prev != nil && prev.Mode == c.Mode && prev.Hash == c.Hash {
		return
	}
	next := store.MonitorContent{Hash: c.Hash, Excerpt: c.Excerpt, Mode: c.Mode}
	changed := prev != nil && prev.Mode == c.Mode
	if changed {
		next.ChangedAt = now.Unix()
		next.PrevExcerpt = prev.Excerpt
	}
	// Kip değişince yeni taban: eski kipin değişiklik bilgisi taşınmaz.
	if err := r.e.store.SaveMonitorContent(ctx, r.m.ID, next, now.Unix()); err != nil {
		r.e.log.Error("içerik özeti yazılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	r.content = &next
	if !changed || inMaint {
		return
	}
	r.e.notifier.Notify(notify.Event{
		Kind: notify.KindContentChange, MonitorID: r.m.ID, MonitorName: r.m.Name, MonitorType: r.m.Type,
		Target: r.checker.Target(r.m.Config), Time: now, URL: r.e.MonitorURL(r.m.ID),
		ContentOld: prev.Excerpt, ContentNew: c.Excerpt,
	})
}
