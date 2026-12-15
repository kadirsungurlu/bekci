package notify

import (
	"context"
	"encoding/json"

	"github.com/kadirsungurlu/bekci/internal/notify/kanal"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ExtKind eklentinin (Pro) kendi olay türü. Kanallar Channels ile seçilir (nil:
// sunucu/monitör kanalları), başlık Title ile üretilir; tekilleştirme anahtarı
// tür + Mount + zaman. Türler Kinds süzgecinde yoktur.
type ExtKind struct {
	Channels func(ctx context.Context, st *store.Store, ev Event) ([]store.Notification, error)
	Title    func(e Event) string
}

var extKinds = map[string]ExtKind{}

// RegisterKind eklenti olay türü kaydeder (init içinde; açık derlemede çağrılmaz).
func RegisterKind(kind string, k ExtKind) {
	if _, dup := extKinds[kind]; dup {
		panic("notify.RegisterKind: " + kind + " iki kez kaydedildi")
	}
	extKinds[kind] = k
	kanal.RegisterKindTitle(kind, k.Title)
}

// ExtraChannels monitör ve sunucu olaylarında temel kanallara eklenecek kanalları
// verir (Pro: müşteri başına bildirim kanalı). Mesh ve eklenti türlerinde çağrılmaz.
// Hata gönderimi durdurmaz: temel kanallar yine gider.
type ExtraChannels func(ctx context.Context, st *store.Store, ev Event) ([]store.Notification, error)

var extraChannels []ExtraChannels

// RegisterExtraChannels ek kanal kaynağı kaydeder (init içinde; açık derlemede çağrılmaz).
func RegisterExtraChannels(fn ExtraChannels) { extraChannels = append(extraChannels, fn) }

// withExtra ek kanalları (kimliğe göre tekil) listeye ekler.
func (d *Dispatcher) withExtra(ctx context.Context, channels []store.Notification, ev Event) []store.Notification {
	if len(extraChannels) == 0 {
		return channels
	}
	have := map[int64]bool{}
	for _, ch := range channels {
		have[ch.ID] = true
	}
	for _, fn := range extraChannels {
		extra, err := fn(ctx, d.store, ev)
		if err != nil {
			d.log.Error("ek bildirim kanalları okunamadı", "monitor", ev.MonitorID, "sunucu", ev.ProbeID, "hata", err)
			continue
		}
		for _, ch := range extra {
			if !have[ch.ID] && ch.Active {
				have[ch.ID] = true
				channels = append(channels, ch)
			}
		}
	}
	return channels
}

// Router bir kanal türünün gönderimini sağlayıcı yerine üstlenir (Pro: nöbet
// kanalı `oncall`, o anın nöbetçisinin kişisel adımlarını kendi kalıcı kuyruğuna
// koyar). Kural hattı (süzgeç, eşleştirme, gecikme) uygulanır; kanalın sessiz
// saatleri yönlendirilen türde YOK SAYILIR (nöbetin amacı bu). nil dönerse
// teslimat yazılır, düzelme bildirimi de aynı kanala (yönlendiriciye) gelir.
type Router func(ctx context.Context, ch store.Notification, ev Event) error

var routers = map[string]Router{}

// RegisterRouter kanal türü yönlendiricisi kaydeder (init içinde; açık derlemede çağrılmaz).
func RegisterRouter(typ string, fn Router) {
	if _, dup := routers[typ]; dup {
		panic("notify.RegisterRouter: " + typ + " iki kez kaydedildi")
	}
	routers[typ] = fn
}

// SendDirect kural hattından geçmeden tek gönderim (yönlendiricinin kişisel
// adımları için; yeniden deneme yok, sonucu çağıran yazar).
func (d *Dispatcher) SendDirect(typ string, cfg json.RawMessage, ev Event) error {
	return d.send(typ, cfg, ev)
}
