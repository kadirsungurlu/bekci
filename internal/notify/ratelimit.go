package notify

import (
	"context"
	"time"

	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kanal başına hız sınırı (ÜRÜN-88).
//
// rate_per_hour > 0 olan kanalda bir saatlik sabit pencerede en çok bu kadar
// ileti gider (toplu özet tek ileti sayılır). Fazlası gönderilmez: olayın
// işlem geçmişine "rate" nedeniyle yazılır ve teslim edilmiş sayılır (aynı
// bildirim eskalasyon/kuyruk taramasında yeniden denenmez). Pencerede ilk
// bastırmada kanala tek "sınıra ulaşıldı" uyarısı gider (sınırı tüketmez).
// Sayaç bellekte: panel yeniden başlayınca pencere sıfırlanır. Örnek
// bildirimler ve yönlendirilen (nöbet) kanallar sınırın dışındadır.

const rateWindow = time.Hour

// SkipRate kanal hız sınırı nedeniyle gönderilmedi.
const SkipRate = "rate"

type rateWin struct {
	start   time.Time
	sent    int
	dropped int
}

// rateTake kanalın penceresinden bir ileti hakkı alır. ok = gönderilebilir;
// notice = bu pencerede ilk bastırma (uyarı gönderilmeli); until pencere sonu.
func (d *Dispatcher) rateTake(ch store.Notification, now time.Time) (ok, notice bool, until time.Time) {
	if ch.RatePerHour <= 0 {
		return true, false, time.Time{}
	}
	d.rateMu.Lock()
	defer d.rateMu.Unlock()
	if d.rates == nil {
		d.rates = map[int64]*rateWin{}
	}
	w := d.rates[ch.ID]
	if w == nil || now.Sub(w.start) >= rateWindow || now.Before(w.start) {
		if w != nil && w.dropped > 0 && d.log != nil {
			d.log.Info("hız sınırı penceresi kapandı", "kanal", ch.Name, "bastirilan", w.dropped)
		}
		w = &rateWin{start: now}
		d.rates[ch.ID] = w
	}
	until = w.start.Add(rateWindow)
	if w.sent < ch.RatePerHour {
		w.sent++
		return true, false, until
	}
	w.dropped++
	return false, w.dropped == 1, until
}

// rateLimited sınır aşıldıysa uyarıyı gönderir, olayları bastırılmış olarak
// kaydeder ve true döner.
func (d *Dispatcher) rateLimited(ch store.Notification, now time.Time, evs ...Event) bool {
	ok, notice, until := d.rateTake(ch, now)
	if ok {
		return false
	}
	lang := ""
	if len(evs) > 0 {
		lang = evs[0].Lang
	}
	if notice && ch.Type != "github" && ch.Type != "jira" {
		n := Event{Kind: KindRateLimit, Time: now, Lang: lang,
			Message: i18n.T(lang, "notify.rate_limit.body", ch.RatePerHour, until.Local().Format("15:04"))}
		n.MonitorName = n.Title()
		_, err := d.sendRetry(ch.Type, ch.Config, n)
		d.noteSend(ch.ID, d.now(), err)
		if err != nil && d.log != nil {
			d.log.Warn("hız sınırı uyarısı gönderilemedi", "kanal", ch.Name, "hata", err)
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	for _, ev := range evs {
		if ev.IncidentID != 0 {
			if err := d.store.RecordDelivery(ctx, ev.IncidentID, ch.ID, ev.Kind, now.Unix()); err != nil && d.log != nil {
				d.log.Error("teslimat kaydı yazılamadı", "olay", ev.IncidentID, "hata", err)
			}
		}
		d.incidentEvent(ev, deliveryData{Event: ev.Kind, ChannelID: ch.ID, Channel: ch.Name, Type: ch.Type, Skipped: SkipRate})
	}
	if d.log != nil {
		d.log.Warn("bildirim hız sınırı nedeniyle gönderilmedi", "kanal", ch.Name, "sinir", ch.RatePerHour, "sayi", len(evs))
	}
	return true
}
