package servers

import (
	"context"
	"encoding/json"
	"strings"
	"time"
	"unicode"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// MaxOOMFilter oom kuralındaki süreç adı süzgecinin en uzun hali.
const MaxOOMFilter = 64

// OOMFilterValid oom kuralının süreç adı süzgeci: boş (tüm süreçler) ya da
// boşluk ve denetim karakteri içermeyen, en çok 64 karakterlik ad.
func OOMFilterValid(name string) bool {
	if name == "" {
		return true
	}
	if len(name) > MaxOOMFilter {
		return false
	}
	for _, r := range name {
		if unicode.IsSpace(r) || unicode.IsControl(r) {
			return false
		}
	}
	return true
}

// oomCount pencere kayıtlarında öldürülen süreç toplamı ve en çok öldürülen
// süreç adı. name doluysa yalnız o ad sayılır (büyük/küçük harf duyarsız);
// adı bilinmeyen kayıtlar (ajan süreç adını bulamadı) yalnız süzgeçsiz kuralda
// sayılır.
func oomCount(list []store.TimelineEvent, name string) (int, string) {
	per := map[string]int{}
	total := 0
	for _, e := range list {
		if e.Kind != EventOOM || (name != "" && !strings.EqualFold(e.Subject, name)) {
			continue
		}
		var d struct {
			Count int `json:"count"`
		}
		_ = json.Unmarshal(e.Data, &d)
		n := max(d.Count, 1)
		total += n
		if e.Subject != "" {
			per[e.Subject] += n
		}
	}
	top, best := name, 0
	for k, n := range per {
		if n > best || (n == best && k < top) {
			top, best = k, n
		}
	}
	return total, top
}

// evaluateOOM oom kuralı (ÜRÜN-164): pencerede (minutes) çekirdek bellek
// yetmediği için en az eşik kadar süreç öldürdüyse olay açılır (konu en çok
// öldürülen süreç), pencere sayısı eşiğin altına inince kapanır. Kaynak ajanın
// vmstat oom_kill + /dev/kmsg ile zaman çizelgesine yazdığı oom kayıtları.
func (s *Service) evaluateOOM(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, now time.Time) {
	list, err := s.store.TimelineEvents(ctx, store.TimelineFilter{
		ProbeIDs: []int64{p.ID},
		Since:    now.Add(-time.Duration(max(a.Minutes, 1)) * time.Minute).Unix(),
		Kinds:    []string{EventOOM},
		Limit:    1000,
	})
	if err != nil {
		s.log.Error("OOM kaydı okunamadı", "sunucu", p.Name, "hata", err)
		return
	}
	n, top := oomCount(list, a.Mount)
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
