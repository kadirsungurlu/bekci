package api

import (
	"context"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// publicLatency durum sayfasında monitör başına son 24 saatin saatlik
// ortalama yanıt süresi (ÜRÜN-20; sayfa ayarı show_latency). Points[i]
// Start+i*3600 saatinin ortalaması, -1 = ölçüm yok. Hedef bilgisi içermez,
// show_targets kapalıyken de gönderilir.
type publicLatency struct {
	Start  int64   `json:"start"`
	Points []int64 `json:"points"`
	AvgMs  int64   `json:"avg_ms"`
	MaxMs  int64   `json:"max_ms"`
}

// publicLatencies saatlik özetten (stats_hourly) gecikme dizilerini kurar;
// hiç ölçümü olmayan monitör (push, grup) haritada yer almaz. Sonuç sayfa
// JSON'uyla birlikte önbelleğe girer.
func (s *Server) publicLatencies(ctx context.Context, ids []int64, now int64) (map[int64]*publicLatency, error) {
	start := now - now%3600 - (publicHours-1)*3600
	hourly, err := s.store.HourlyFor(ctx, ids, start)
	if err != nil {
		return nil, err
	}
	return buildLatencies(hourly, start), nil
}

func buildLatencies(hourly map[int64][]store.Bucket, start int64) map[int64]*publicLatency {
	out := map[int64]*publicLatency{}
	for id, bs := range hourly {
		l := &publicLatency{Start: start, Points: make([]int64, publicHours)}
		for i := range l.Points {
			l.Points[i] = -1
		}
		var sum, cnt int64
		for _, b := range bs {
			i := (b.Time - start) / 3600
			if i < 0 || i >= int64(publicHours) || b.PingAvg < 0 {
				continue
			}
			l.Points[i] = b.PingAvg
			sum += b.PingAvg
			cnt++
			l.MaxMs = max(l.MaxMs, b.PingAvg)
		}
		if cnt == 0 {
			continue
		}
		l.AvgMs = (sum + cnt/2) / cnt
		out[id] = l
	}
	return out
}

// setLatency gecikme dizilerini monitör verilerine ekler.
func (d monitorData) setLatency(lat map[int64]*publicLatency) {
	for id, l := range lat {
		if pub, ok := d.pub[id]; ok {
			pub.Latency = l
			d.pub[id] = pub
		}
	}
}
