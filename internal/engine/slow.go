package engine

import (
	"context"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/i18n"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Yavaş yanıt uyarısı ("degraded") -------------------------------------------------------
//
// Monitörde eşik (SlowMs) tanımlıysa son SlowChecks başarılı kontrolün
// ortalama yanıt süresi eşiği aşınca bir "yavaş yanıt" olayı açılır ve uyarı
// bildirimi gider; ortalama eşiğin %90'ının altına inince olay kapanır ve düzelme
// gider (histerezis: eşiğin hemen çevresinde gidip gelen süre her kontrolde
// bildirim üretmez). Uptime ve monitörün durumu etkilenmez. Çok konumlu
// monitörde birleşik sonucun ortalaması (çalışan konumların ortalaması) kullanılır.
//
// Kesintide (DOWN) pencere sıfırlanır ve açık yavaş yanıt olayı bildirimsiz
// kapanır (kritik zaten gider); bakımda değerlendirme yapılmaz.

// slowRecoverRatio eşiğin bu oranının altına inince "normale döndü".
const slowRecoverRatio = 0.9

// restoreSlow yeniden başlatmada açık yavaş yanıt olayını bulur; eşik
// kaldırıldıysa olay ilk sonuçta kapatılır (slowStep).
func (r *runner) restoreSlow(ctx context.Context) {
	if id, err := r.e.store.OpenDegradedIncidentID(ctx, r.m.ID); err == nil {
		r.slowID = id
	}
}

// slowStep bir sonuçtan sonra yavaş yanıt durumunu günceller.
func (r *runner) slowStep(ctx context.Context, now time.Time, status int, inMaint bool, res check.Result) {
	if r.m.SlowMs <= 0 && r.m.SlowFactor <= 0 {
		// Eşik yok (ya da kaldırıldı): açık olay varsa kapatılır.
		if r.m.Slow || r.slowID != 0 {
			r.endSlow(ctx, now, i18n.T(i18n.TR, "incident.degraded.disabled"), 0, false)
		}
		return
	}
	if inMaint {
		return
	}
	if status != store.StatusUp || res.PingMs < 0 {
		if status == store.StatusDown {
			r.slowPings = r.slowPings[:0]
			if r.m.Slow || r.slowID != 0 {
				r.endSlow(ctx, now, i18n.T(i18n.TR, "incident.degraded.outage"), 0, false)
			}
		}
		return
	}
	n := r.m.SlowChecks
	if n <= 0 {
		n = store.DefaultSlowChecks
	}
	r.slowPings = append(r.slowPings, res.PingMs)
	if len(r.slowPings) > n {
		r.slowPings = r.slowPings[len(r.slowPings)-n:]
	}
	if len(r.slowPings) < n {
		return
	}
	var sum int64
	for _, p := range r.slowPings {
		sum += p
	}
	avg := sum / int64(len(r.slowPings))
	threshold, base := r.slowThreshold(ctx, now)
	if threshold <= 0 {
		// Yalnız sapma eşiği var ve taban henüz yok (yeni monitör): olay
		// açılmaz; açık olay varsa sürer.
		return
	}
	r.slowCur, r.slowBase = threshold, base
	switch {
	case !r.m.Slow && avg > threshold:
		r.beginSlow(ctx, now, avg, n)
	case r.m.Slow && float64(avg) < float64(threshold)*slowRecoverRatio:
		r.endSlow(ctx, now, "", avg, true)
	case r.m.Slow:
		if err := r.e.store.UpdateDegradedIncident(ctx, r.m.ID, avg); err != nil {
			r.e.log.Error("yavaş yanıt olayı güncellenemedi", "monitor", r.m.Name, "hata", err)
		}
	}
}

func (r *runner) beginSlow(ctx context.Context, now time.Time, avg int64, n int) {
	d := store.DegradedIncidentData{ThresholdMs: int(r.slowCur), Checks: n, AvgMs: avg, PeakMs: avg, LastMs: avg,
		BaselineMs: r.slowBase}
	if r.slowBase > 0 {
		d.Factor = r.m.SlowFactor
	}
	id, err := r.e.store.StartDegradedIncident(ctx, r.m.ID, now.Unix(), d)
	if err != nil {
		r.e.log.Error("yavaş yanıt olayı açılamadı", "monitor", r.m.Name, "hata", err)
	}
	if err := r.e.store.SetMonitorSlow(ctx, r.m.ID, true); err != nil {
		r.e.log.Error("yavaş durumu yazılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	r.m.Slow, r.slowID = true, id
	r.e.log.Warn("monitör yavaş yanıt veriyor", "monitor", r.m.Name, "ortalama_ms", avg, "esik_ms", r.slowCur, "taban_ms", r.slowBase)
	r.notifySlow(notify.KindSlow, now, id, avg, n, 0)
}

// endSlow yavaş yanıt olayını kapatır; alert=true ise düzelme bildirimi gider
// (kesintiye dönüşme ve eşik kaldırma sessizdir).
func (r *runner) endSlow(ctx context.Context, now time.Time, msg string, avg int64, alert bool) {
	if avg > 0 {
		if err := r.e.store.UpdateDegradedIncident(ctx, r.m.ID, avg); err != nil {
			r.e.log.Error("yavaş yanıt olayı güncellenemedi", "monitor", r.m.Name, "hata", err)
		}
	}
	id, started, err := r.e.store.ResolveDegradedIncident(ctx, r.m.ID, now.Unix(), msg)
	if err != nil {
		r.e.log.Error("yavaş yanıt olayı kapatılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	if err := r.e.store.SetMonitorSlow(ctx, r.m.ID, false); err != nil {
		r.e.log.Error("yavaş durumu yazılamadı", "monitor", r.m.Name, "hata", err)
		return
	}
	r.m.Slow, r.slowID = false, 0
	if id == 0 || !alert {
		return
	}
	n := r.m.SlowChecks
	if n <= 0 {
		n = store.DefaultSlowChecks
	}
	r.e.log.Info("monitörün yanıt süresi normale döndü", "monitor", r.m.Name, "ortalama_ms", avg)
	r.notifySlow(notify.KindSlowResolved, now, id, avg, n, now.Sub(time.Unix(started, 0)))
}

func (r *runner) notifySlow(kind string, now time.Time, incidentID int64, avg int64, n int, downtime time.Duration) {
	ev := notify.Event{
		Kind: kind, MonitorID: r.m.ID, MonitorName: r.m.Name, MonitorType: r.m.Type,
		Target: r.checker.Target(r.m.Config), Time: now, Downtime: downtime,
		Value: float64(avg), Threshold: float64(r.slowCur), Checks: n,
		URL: r.e.MonitorURL(r.m.ID), IncidentID: incidentID,
	}
	if incidentID != 0 {
		ev.IncidentURL = r.e.IncidentURL(incidentID)
	}
	r.e.notifier.Notify(ev)
}

// slowBaselineTTL taban p95 bu süre önbellekte tutulur (saat değişince de yenilenir).
const slowBaselineTTL = 10 * time.Minute

// slowThreshold etkin eşik: sabit eşik (SlowMs) ve sapma eşiğinin (taban p95 x
// SlowFactor, en az SlowMinMs) küçüğü. Taban bilinmiyorsa yalnız sabit eşik;
// ikisi de yoksa 0. base kullanılan taban p95 (sapma eşiği etkin değilse 0).
func (r *runner) slowThreshold(ctx context.Context, now time.Time) (threshold, base int64) {
	threshold = int64(r.m.SlowMs)
	if r.m.SlowFactor <= 0 {
		return threshold, 0
	}
	hour := now.Unix() / 3600
	if hour != r.slowBaseHour || now.Sub(r.slowBaseAt) > slowBaselineTTL {
		b, err := r.e.store.SlowBaseline(ctx, r.m.ID, now.Unix())
		if err != nil {
			r.e.log.Error("yanıt süresi tabanı okunamadı", "monitor", r.m.Name, "hata", err)
			b = r.slowBaseVal
		}
		r.slowBaseVal, r.slowBaseHour, r.slowBaseAt = b, hour, now
	}
	if r.slowBaseVal <= 0 {
		return threshold, 0
	}
	dyn := int64(float64(r.slowBaseVal) * r.m.SlowFactor)
	if dyn < int64(r.m.SlowMinMs) {
		dyn = int64(r.m.SlowMinMs)
	}
	if threshold > 0 && threshold <= dyn {
		return threshold, 0
	}
	return dyn, r.slowBaseVal
}
