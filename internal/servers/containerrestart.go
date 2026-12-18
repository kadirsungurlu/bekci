package servers

import (
	"context"
	"encoding/json"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// restartCount pencere kayıtlarında konteyner başına yeniden başlama toplamı
// (kayıttaki delta; eski kayıtta delta yoksa 1). name doluysa yalnız o
// konteyner, boşsa en çok yeniden başlayan konteyner ve sayısı döner.
func restartCount(list []store.TimelineEvent, name string) (string, int) {
	per := map[string]int{}
	for _, e := range list {
		if e.Kind != EventContainerRestarted || (name != "" && e.Subject != name) {
			continue
		}
		var d struct {
			Delta int `json:"delta"`
		}
		_ = json.Unmarshal(e.Data, &d)
		per[e.Subject] += max(d.Delta, 1)
	}
	top, best := name, 0
	for k, n := range per {
		if n > best || (n == best && k < top) {
			top, best = k, n
		}
	}
	return top, best
}

// evaluateContainerRestart container_restart kuralı: pencerede (minutes) bir
// konteyner en az eşik kadar yeniden başladıysa olay açılır (konu konteyner
// adı), pencere sayısı eşiğin altına inince kapanır. Kaynak envanter farkının
// zaman çizelgesine yazdığı container_restarted kayıtları; envanter yoksa
// kayıt da olmaz, kural sessiz kalır.
func (s *Service) evaluateContainerRestart(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, now time.Time) {
	list, err := s.store.TimelineEvents(ctx, store.TimelineFilter{
		ProbeIDs: []int64{p.ID},
		Since:    now.Add(-time.Duration(max(a.Minutes, 1)) * time.Minute).Unix(),
		Kinds:    []string{EventContainerRestarted},
		Limit:    1000,
	})
	if err != nil {
		s.log.Error("konteyner yeniden başlama kaydı okunamadı", "sunucu", p.Name, "hata", err)
		return
	}
	top, n := restartCount(list, a.Mount)
	v := float64(n)
	if !a.Firing {
		if lvl := levelOf(a, v, ""); lvl != "" {
			a.Level = lvl
			s.fire(ctx, p, host, a, v, now, nil, top)
		}
		return
	}
	lvl := ""
	switch {
	case v >= a.Threshold:
		lvl = store.LevelCritical
	case a.WarnThreshold > 0 && v >= a.WarnThreshold:
		lvl = store.LevelWarning
	}
	switch {
	case lvl == "":
		s.resolve(ctx, p, host, a, v, now, nil)
	case lvl != a.Level:
		s.changeLevel(ctx, p, host, a, lvl, v, now)
	default:
		if err := s.store.UpdateServerIncidentValue(ctx, a.ID, v); err != nil {
			s.log.Error("sunucu olayının değeri yazılamadı", "sunucu", p.Name, "hata", err)
		}
	}
}
