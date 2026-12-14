package engine

import (
	"context"
	"time"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Monitör bağımlılığı (ÜRÜN-2): monitörün üst monitörü (monitors.depends_on)
// çalışmıyorsa alt monitörün olayı yine açılır ama kesinti bildirimi
// gönderilmez; işlem geçmişine "üst monitör <ad> kapalı" yazılır. Üst monitör
// henüz tekrar deniyorsa (PENDING) bildirim bekletilir: aynı anda düşen
// monitörlerde alt monitör üstten önce DOWN'a geçebilir. Sonraki kontrolde
// üst DOWN ise bastırılır, düzeldiyse bildirim geç de olsa gönderilir. Alt
// monitör hâlâ çalışmıyorken üst monitör düzelirse sorun artık alt monitörün
// kendisindedir: kesinti bildirimi o an gönderilir. Bildirimi gitmemiş
// kesintinin düzelme bildirimi de gönderilmez.

const (
	depSuppressed = "suppressed" // üst kapalı: bildirim gönderilmedi
	depHeld       = "held"       // üst tekrar deniyor: bildirim bekletildi
	depReleased   = "released"   // üst çalışıyor: bekletilen bildirim gönderildi
)

// parentState üst monitörün durumu: down (DOWN), pending (tekrar deniyor) ya
// da ikisi de değil. Üst yoksa, durdurulmuşsa ya da okunamazsa bastırma yok.
func (r *runner) parentState(ctx context.Context) (name string, down, pending bool) {
	pid := r.m.DependsOn
	if pid == 0 || pid == r.m.ID {
		return "", false, false
	}
	p, err := r.e.store.GetMonitor(ctx, pid)
	if err != nil || !p.Active {
		return "", false, false
	}
	return p.Name, p.Status == store.StatusDown, p.Status == store.StatusPending
}

func (r *runner) depEvent(ctx context.Context, now time.Time, state, parent string) {
	r.addEvents(ctx, r.incidentID, store.IncidentEvent{Time: now.Unix(), Kind: store.EventDependency,
		Message: "Üst monitör " + parent + " kapalı",
		Data:    store.EventData(map[string]any{"parent_id": r.m.DependsOn, "parent": parent, "state": state})})
}

// notifyDown kesinti bildirimi; üst monitör çalışmıyorsa bastırır ya da bekletir.
func (r *runner) notifyDown(ctx context.Context, now time.Time, msg string) {
	r.depHold, r.depMuted = false, false
	name, down, pending := r.parentState(ctx)
	switch {
	case down:
		r.depMuted = true
		r.depEvent(ctx, now, depSuppressed, name)
	case pending:
		r.depHold = true
		r.depEvent(ctx, now, depHeld, name)
	default:
		r.notify(notify.KindDown, now, msg, 0)
	}
}

// depStep kesinti sürerken: bekletilen ya da bastırılan bildirimi üst
// monitörün durumuna göre yeniden değerlendirir. true: bildirim hâlâ bastırılı
// (hatırlatma da gönderilmez).
func (r *runner) depStep(ctx context.Context, now time.Time, msg string) bool {
	if !r.depHold && !r.depMuted {
		return false
	}
	name, down, pending := r.parentState(ctx)
	switch {
	case down:
		if r.depHold {
			r.depHold, r.depMuted = false, true
			r.depEvent(ctx, now, depSuppressed, name)
		}
		return true
	case pending:
		return true // üst henüz karar vermedi; bekle
	}
	r.depHold, r.depMuted = false, false
	r.depEvent(ctx, now, depReleased, name)
	r.notify(notify.KindDown, now, msg, 0)
	return false
}

// depSilentUp kesinti bildirimi hiç gitmediyse düzelme bildirimi de gitmez.
func (r *runner) depSilentUp() bool {
	silent := r.depHold || r.depMuted
	r.depHold, r.depMuted = false, false
	return silent
}
