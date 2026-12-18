package servers

// Aylık ağ trafiği (ÜRÜN-119): ay içindeki toplam alınan/gönderilen bayt ve
// 95. yüzdelik (faturalamadaki "burstable" ölçüsü). Kaynak grafik özetleridir:
// son 4 hafta 10 dakikalık, daha eski aylar saatlik kovalar (10 dk özetleri 30
// günde budanır). Toplam = kova ortalaması x kova süresi; ajanın gönderemediği
// kovalar sayılmaz (Coverage bunu gösterir). Yüzdelik kova ortalamaları
// üzerinden hesaplanır, kısa tepeler yumuşar: ölçü yaklaşıktır.

import (
	"context"
	"math"
	"sort"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Traffic aylık trafik özeti. Hızlar bayt/sn.
type Traffic struct {
	Month    string  `json:"month"` // YYYY-AA
	From     int64   `json:"from"`
	To       int64   `json:"to"`
	Res      int     `json:"res"`      // kova (dk): 10 ya da 60
	Buckets  int     `json:"buckets"`  // veri olan kova sayısı
	Coverage float64 `json:"coverage"` // veri olan süre / geçen süre (0-1)
	RxBytes  float64 `json:"rx_bytes"`
	TxBytes  float64 `json:"tx_bytes"`
	RxP95    float64 `json:"rx_p95_bps"`
	TxP95    float64 `json:"tx_p95_bps"`
	P95      float64 `json:"p95_bps"` // kova başına max(alınan, gönderilen) değerlerinin 95. yüzdeliği
	RxMax    float64 `json:"rx_max_bps"`
	TxMax    float64 `json:"tx_max_bps"`
}

// ParseMonth "YYYY-AA" biçimini loc'ta ayın başına çevirir; boşsa içinde
// bulunulan ay.
func ParseMonth(v string, now time.Time) (time.Time, bool) {
	if v == "" {
		return time.Date(now.Year(), now.Month(), 1, 0, 0, 0, 0, now.Location()), true
	}
	t, err := time.ParseInLocation("2006-01", v, now.Location())
	if err != nil || t.After(now) || t.Year() < 2000 {
		return time.Time{}, false
	}
	return t, true
}

// Traffic id ajanının month ayındaki trafiği (month ayın başı).
func (s *Service) Traffic(ctx context.Context, id int64, month time.Time) (Traffic, error) {
	now := s.now()
	from, end := month, month.AddDate(0, 1, 0)
	out := Traffic{Month: month.Format("2006-01"), From: from.Unix(), To: end.Unix(), Res: store.ServerRes10}
	if from.Before(now.AddDate(0, 0, -28)) {
		out.Res = store.ServerRes60
	}
	upto := min(end.Unix(), now.Unix()+1)
	pts, err := s.points(ctx, id, out.Res, from.Unix(), upto)
	if err != nil {
		return out, err
	}
	sec := float64(out.Res * 60)
	rx := make([]float64, 0, len(pts))
	tx := make([]float64, 0, len(pts))
	both := make([]float64, 0, len(pts))
	for _, p := range pts {
		out.RxBytes += p.NetRxBps * sec
		out.TxBytes += p.NetTxBps * sec
		rx, tx, both = append(rx, p.NetRxBps), append(tx, p.NetTxBps), append(both, max(p.NetRxBps, p.NetTxBps))
	}
	out.Buckets = len(pts)
	if span := float64(upto - from.Unix()); span > 0 {
		out.Coverage = math.Min(1, math.Round(float64(len(pts))*sec/span*1000)/1000)
	}
	out.RxP95, out.RxMax = p95(rx)
	out.TxP95, out.TxMax = p95(tx)
	out.P95, _ = p95(both)
	out.RxBytes, out.TxBytes = math.Round(out.RxBytes), math.Round(out.TxBytes)
	return out, nil
}

// p95 en yakın sıra yöntemiyle 95. yüzdelik ve en büyük değer.
func p95(v []float64) (float64, float64) {
	if len(v) == 0 {
		return 0, 0
	}
	sort.Float64s(v)
	i := int(math.Ceil(0.95*float64(len(v)))) - 1
	return math.Round(v[max(i, 0)]), math.Round(v[len(v)-1])
}
