package servers

// Mobil sunucu ayrıntısı için seyreltilmiş seri (MOBIL-TASARIM-2 P4):
// GET /api/servers/{id}/stats?lite=1. Noktalar en çok LiteMaxPoints kovaya
// toplanır; her kova için ortalama ve en büyük değer döner. Bölüm, konteyner
// ve takas ayrıntısı yoktur (telefon grafiği bunları çizmez).

// LiteMaxPoints lite serinin en çok nokta sayısı.
const LiteMaxPoints = 96

type LitePoint struct {
	T       int64    `json:"t"` // kovanın ilk noktasının zamanı
	CPU     float64  `json:"cpu"`
	CPUMax  float64  `json:"cpu_max"`
	Mem     float64  `json:"mem"` // kullanılan bellek yüzdesi
	MemMax  float64  `json:"mem_max"`
	Disk    float64  `json:"disk"` // en dolu bölüm yüzdesi
	DiskMax float64  `json:"disk_max"`
	Load1   float64  `json:"load1"`
	LoadMax float64  `json:"load1_max"`
	Rx      float64  `json:"net_rx_bps"`
	RxMax   float64  `json:"net_rx_max"`
	Tx      float64  `json:"net_tx_bps"`
	TxMax   float64  `json:"net_tx_max"`
	Temp    *float64 `json:"temp"`
	TempMax *float64 `json:"temp_max"`
}

type LiteSeries struct {
	Range    string      `json:"range"`
	From     int64       `json:"from"`
	To       int64       `json:"to"`
	Interval int         `json:"interval"` // kova genişliği (sn)
	Points   []LitePoint `json:"points"`
}

// Lite seriyi en çok max kovaya seyreltir; kovalar zaman eksenine eşit
// bölünür (boş kova atlanır), böylece boşluklar korunur.
func Lite(s Series, max int) LiteSeries {
	if max <= 0 {
		max = LiteMaxPoints
	}
	span := s.To - s.From
	width := int64(s.Interval)
	if width <= 0 {
		width = 60
	}
	if n := (span + width - 1) / width; n > int64(max) {
		width = (span + int64(max) - 1) / int64(max)
	}
	out := LiteSeries{Range: s.Range, From: s.From, To: s.To, Interval: int(width), Points: []LitePoint{}}
	var cur LitePoint
	var n, nt int
	var key int64 = -1
	flush := func() {
		if n == 0 {
			return
		}
		f := float64(n)
		cur.CPU /= f
		cur.Mem /= f
		cur.Disk /= f
		cur.Load1 /= f
		cur.Rx /= f
		cur.Tx /= f
		if nt > 0 {
			v := *cur.Temp / float64(nt)
			cur.Temp = &v
		}
		out.Points = append(out.Points, cur)
	}
	for _, p := range s.Points {
		k := (p.T - s.From) / width
		if k < 0 {
			k = 0
		}
		if k >= int64(max) {
			k = int64(max) - 1
		}
		if k != key {
			flush()
			key, n, nt = k, 0, 0
			cur = LitePoint{T: p.T}
		}
		mem := 0.0
		if p.MemTotal > 0 {
			mem = float64(p.MemUsed) * 100 / float64(p.MemTotal)
		}
		cpuMax := max64(p.CPUMax, p.CPU)
		n++
		cur.CPU += p.CPU
		cur.CPUMax = max64(cur.CPUMax, cpuMax)
		cur.Mem += mem
		cur.MemMax = max64(cur.MemMax, mem)
		cur.Disk += p.DiskPct
		cur.DiskMax = max64(cur.DiskMax, p.DiskPct)
		cur.Load1 += p.Load1
		cur.LoadMax = max64(cur.LoadMax, p.Load1)
		cur.Rx += p.NetRxBps
		cur.RxMax = max64(cur.RxMax, p.NetRxBps)
		cur.Tx += p.NetTxBps
		cur.TxMax = max64(cur.TxMax, p.NetTxBps)
		if p.Temp != nil {
			t := *p.Temp
			if cur.Temp == nil {
				cur.Temp, cur.TempMax = new(float64), new(float64)
				*cur.TempMax = t
			}
			*cur.Temp += t
			*cur.TempMax = max64(*cur.TempMax, t)
			nt++
		}
	}
	flush()
	return out
}

func max64(a, b float64) float64 {
	if a > b {
		return a
	}
	return b
}
