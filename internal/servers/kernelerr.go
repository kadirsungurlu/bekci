package servers

import (
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// MetricKernelErr pencerede çekirdek günlüğüne düşen hata satırı sayısı
// (ÜRÜN-135b, Linux). Kaynak zaman çizelgesindeki io_error/fs_error/mce/
// hung_task/segfault kayıtları; mount = tür süzgeci (virgüllü liste, boş =
// io_error,fs_error,mce). Olayın konusu en çok tekrarlanan "aygıt (tür)".
const MetricKernelErr = "kernel_err"

// kernelErrSevere süzgeç boşken sayılan türler (veri kaybı ya da donanım).
var kernelErrSevere = []string{metrics.HostEventIOError, metrics.HostEventFSError, metrics.HostEventMCE}

// KernelErrKinds kural süzgecinin türleri (bilinmeyen tür atlanır).
func KernelErrKinds(filter string) []string {
	if strings.TrimSpace(filter) == "" {
		return kernelErrSevere
	}
	var out []string
	for _, k := range metrics.KernelEventKinds {
		for _, f := range strings.Split(filter, ",") {
			if strings.TrimSpace(f) == k {
				out = append(out, k)
				break
			}
		}
	}
	return out
}

// NormalizeKernelErrFilter süzgeci doğrular ve sabit sıraya çevirir; geçersiz
// ya da yinelenen türde false döner. Önem sırasıyla seçilmiş üç tür boş
// süzgece eşittir.
func NormalizeKernelErrFilter(filter string) (string, bool) {
	filter = strings.TrimSpace(filter)
	if filter == "" {
		return "", true
	}
	parts := strings.Split(filter, ",")
	seen := map[string]bool{}
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if !slices.Contains(metrics.KernelEventKinds, p) || seen[p] {
			return "", false
		}
		seen[p] = true
	}
	kinds := KernelErrKinds(filter)
	if slices.Equal(kinds, kernelErrSevere) {
		return "", true
	}
	return strings.Join(kinds, ","), true
}

// kernelErrCount pencere kayıtlarının toplam sayısı ve en sık "konu (tür)".
func kernelErrCount(list []store.TimelineEvent) (int, string) {
	per := map[string]int{}
	total := 0
	for _, e := range list {
		var d struct {
			Count int `json:"count"`
		}
		_ = json.Unmarshal(e.Data, &d)
		n := max(d.Count, 1)
		total += n
		key := e.Kind
		if e.Subject != "" {
			key = e.Subject + " (" + e.Kind + ")"
		}
		per[key] += n
	}
	top, best := "", 0
	for k, n := range per {
		if n > best || (n == best && k < top) {
			top, best = k, n
		}
	}
	return total, top
}

// evaluateKernelErr kernel_err kuralı: pencerede (minutes) süzgeçteki
// türlerden en az eşik kadar satır varsa olay açılır, altına inince kapanır.
func (s *Service) evaluateKernelErr(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, now time.Time) {
	list, err := s.store.TimelineEvents(ctx, store.TimelineFilter{
		ProbeIDs: []int64{p.ID},
		Since:    now.Add(-time.Duration(max(a.Minutes, 1)) * time.Minute).Unix(),
		Kinds:    KernelErrKinds(a.Mount),
		Limit:    1000,
	})
	if err != nil {
		s.log.Error("çekirdek hata kaydı okunamadı", "sunucu", p.Name, "hata", err)
		return
	}
	n, top := kernelErrCount(list)
	v := float64(n)
	if !a.Firing {
		if lvl := levelOf(a, v, ""); lvl != "" {
			a.Level = lvl
			s.fire(ctx, p, host, a, v, now, nil, top)
		}
		return
	}
	// Sayı birden düşebilir: histerezis yok, eşiğin altı kapanır.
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
