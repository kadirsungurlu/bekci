package engine

import (
	"context"
	"fmt"
	"time"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Kararsızlık (flapping) algılama (ÜRÜN-114). İzleyicinin onaylanmış durumu
// (çalışmıyor <-> çalışıyor) FlapWindow dakika içinde FlapChanges kez
// değişirse izleyici kararsız sayılır: olaylar yine açılıp kapanır ama
// kesinti/düzelme/hatırlatma bildirimleri gitmez. Pencere boyunca değişim
// olmazsa kararsızlık biter; son durum kullanıcıya en son söylenenden
// farklıysa tek bildirim gider. Durum bellektedir (yeniden başlatmada sıfırlanır).
type flapState struct {
	changes []time.Time // pencere içindeki durum değişimleri
	on      bool
	count   int   // kararsızlık boyunca toplam değişim
	lastInc int64 // kararsızlık sırasında son açılan olay (bitiş kaydı için)
	told    int   // kullanıcıya son bildirilen durum (StatusDown/StatusUp; 0 = yok)
}

func (r *runner) flapWindow() time.Duration {
	return time.Duration(r.m.FlapWindow()) * time.Minute
}

// flapChange onaylanmış bir durum değişimini kaydeder. true: izleyici
// kararsız, bu değişimin bildirimi bastırılmalı.
func (r *runner) flapChange(ctx context.Context, now time.Time) bool {
	f := &r.flap
	if r.m.FlapChanges <= 0 {
		f.changes, f.on = nil, false
		return false
	}
	cut := now.Add(-r.flapWindow())
	kept := f.changes[:0]
	for _, t := range f.changes {
		if t.After(cut) {
			kept = append(kept, t)
		}
	}
	f.changes = append(kept, now)
	if r.incidentID != 0 {
		f.lastInc = r.incidentID
	}
	if f.on {
		f.count++
		return true
	}
	if len(f.changes) < r.m.FlapChanges {
		return false
	}
	f.on, f.count = true, len(f.changes)
	r.addEvents(ctx, f.lastInc, store.IncidentEvent{Time: now.Unix(), Kind: store.EventFlapping,
		Message: fmt.Sprintf("Kararsız: %d dakikada %d durum değişimi; bildirimler bastırılıyor", r.m.FlapWindow(), len(f.changes)),
		Data:    store.EventData(map[string]any{"state": "start", "changes": len(f.changes), "window_min": r.m.FlapWindow()})})
	r.e.log.Warn("monitör kararsız", "monitor", r.m.Name, "degisim", len(f.changes))
	return true
}

// flapCalm her sonuçtan sonra: kararsızlık sürüyorsa ve pencere boyunca
// değişim olmadıysa biter; son durum söylenenden farklıysa tek bildirim.
func (r *runner) flapCalm(ctx context.Context, now time.Time, status int, msg string) {
	f := &r.flap
	if !f.on || (status != store.StatusUp && status != store.StatusDown) {
		return
	}
	if len(f.changes) > 0 && now.Sub(f.changes[len(f.changes)-1]) < r.flapWindow() {
		return
	}
	count := f.count
	f.on, f.changes, f.count = false, nil, 0
	inc := r.incidentID
	if inc == 0 {
		inc = f.lastInc
	}
	f.lastInc = 0
	r.addEvents(ctx, inc, store.IncidentEvent{Time: now.Unix(), Kind: store.EventFlapping,
		Message: fmt.Sprintf("Kararsızlık sona erdi (%d durum değişimi)", count),
		Data:    store.EventData(map[string]any{"state": "end", "changes": count, "status": status})})
	r.e.log.Info("monitör kararlı", "monitor", r.m.Name, "degisim", count)
	text := fmt.Sprintf("Kararsızlık sona erdi (%d durum değişimi): %s", count, msg)
	switch {
	case status == store.StatusDown && f.told != store.StatusDown:
		r.notifyDown(ctx, now, text)
	case status == store.StatusUp && f.told == store.StatusDown:
		r.notify(notify.KindUp, now, text, 0)
	}
}

// flapTold gönderilen bildirimin durumunu hatırlar (runner.notify çağırır).
func (r *runner) flapTold(kind string) {
	switch kind {
	case notify.KindDown:
		r.flap.told = store.StatusDown
	case notify.KindUp:
		r.flap.told = store.StatusUp
	}
}
