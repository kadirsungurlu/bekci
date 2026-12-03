package api

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Mobil ana ekranın v2 alanları (MOBIL-TASARIM-2 8/9, P1-P3): Nöbet kadranı
// (dial), sıkıştırılmış izleyici satırları (monitors) ve sorun kartı çizgisi
// (problem_monitors[].pings, loc_states). Ana ekran tek istek kalır.

const (
	mobileDialTTL = 60 * time.Second
	mobileHours   = 24 // kadran orta halka ve satır çizgisi: son 24 saat
	mobileDays    = 30 // kadran dış halka: son 30 yerel gün
)

// Kadran dilim değerleri.
const (
	dialNoData = -1
	dialClean  = 0
	dialWarn   = 1 // kısmi: bazı kontroller başarısız, kısmi kesinti ya da yavaş yanıt olayı
	dialDown   = 2 // kesinti: dilim boyunca hiç başarılı kontrol yok ya da kesinti olayı
)

type mobileDial struct {
	H24          []int    `json:"h24"`
	D30          []int    `json:"d30"`
	Uptime24h    *float64 `json:"uptime_24h"`
	Uptime30d    *float64 `json:"uptime_30d"`
	Incidents30d int      `json:"incidents_30d"`
}

type mobileDialEntry struct {
	until time.Time
	v     mobileDial
}

// mobileDialCache kadranı görünürlük anahtarıyla 60 sn tutar (her açılışta 30
// günlük özet sorgusu çalışmasın). Server alanı; sıfır değeri kullanılabilir.
type mobileDialCache struct {
	mu sync.Mutex
	m  map[string]mobileDialEntry
}

// mobileMonitorRow Durum ve İzleyiciler ekranının satırı.
type mobileMonitorRow struct {
	ID            int64    `json:"id"`
	Name          string   `json:"name"`
	Type          string   `json:"type"`
	Status        int      `json:"status"`
	Active        bool     `json:"active"`
	InMaintenance bool     `json:"in_maintenance"`
	Uptime24h     *float64 `json:"uptime_24h"`
	H             []*int64 `json:"h"` // saatlik ortalama ms, eskiden yeniye; ölçüm yoksa null
	D             []int    `json:"d"` // saatte başarısız kontrol varsa 1
	LastPing      *int64   `json:"last_ping"`
}

func bucketState(up, down int64) int {
	switch {
	case up+down == 0:
		return dialNoData
	case down == 0:
		return dialClean
	case up == 0:
		return dialDown
	}
	return dialWarn
}

func pctOf(up, down int64) *float64 {
	if up+down == 0 {
		return nil
	}
	p := 100 * float64(up) / float64(up+down)
	return &p
}

func hourStart(now time.Time) int64 {
	return now.Unix() - now.Unix()%3600 - (mobileHours-1)*3600
}

// mobileRows görünür monitörlerin satırları (hourly: HourlyAll, son 24 saat).
func (s *Server) mobileRows(monitors []store.Monitor, hourly map[int64][]store.Bucket, now time.Time) []mobileMonitorRow {
	start := hourStart(now)
	rows := make([]mobileMonitorRow, 0, len(monitors))
	for _, m := range monitors {
		row := mobileMonitorRow{ID: m.ID, Name: m.Name, Type: m.Type, Status: m.Status, Active: m.Active,
			InMaintenance: s.engine.InMaintenance(m.ID, now),
			H:             make([]*int64, mobileHours), D: make([]int, mobileHours)}
		var up, down int64
		for _, b := range hourly[m.ID] {
			i := int((b.Time - start) / 3600)
			if b.Time < start || i >= mobileHours {
				continue
			}
			up, down = up+b.Up, down+b.Down
			if b.PingAvg >= 0 {
				p := b.PingAvg
				row.H[i] = &p
			}
			if b.Down > 0 {
				row.D[i] = 1
			}
		}
		row.Uptime24h = pctOf(up, down)
		if m.LastCheckAt > 0 && m.LastPingMs >= 0 && m.Status == store.StatusUp {
			p := m.LastPingMs
			row.LastPing = &p
		}
		rows = append(rows, row)
	}
	return rows
}

func dialKey(vis visibility) string {
	if vis.all {
		return "all"
	}
	ids := vis.list()
	slices.Sort(ids)
	var b strings.Builder
	for _, id := range ids {
		b.WriteString(strconv.FormatInt(id, 10))
		b.WriteByte(',')
	}
	return b.String()
}

// mobileDialFor görünür monitörlerin kadranı (60 sn önbellekli).
func (s *Server) mobileDialFor(ctx context.Context, vis visibility, monitors []store.Monitor, hourlyFn func() (map[int64][]store.Bucket, error), now time.Time) (mobileDial, error) {
	key := dialKey(vis)
	c := &s.mdial
	c.mu.Lock()
	if e, ok := c.m[key]; ok && now.Before(e.until) {
		c.mu.Unlock()
		return e.v, nil
	}
	c.mu.Unlock()

	d := mobileDial{H24: make([]int, mobileHours), D30: make([]int, mobileDays)}
	for i := range d.H24 {
		d.H24[i] = dialNoData
	}
	for i := range d.D30 {
		d.D30[i] = dialNoData
	}
	ids := make([]int64, 0, len(monitors))
	for _, m := range monitors {
		ids = append(ids, m.ID)
	}
	hStart := hourStart(now)

	// Günlük halka: yerel gün (store saat dilimi), bugün dahil 30 gün.
	loc := s.store.Location()
	if loc == nil {
		loc = time.Local
	}
	y, mo, dd := now.In(loc).Date()
	dayStart := func(i int) int64 { // i: 0 en eski, 29 bugün
		return time.Date(y, mo, dd-(mobileDays-1)+i, 0, 0, 0, 0, loc).Unix()
	}
	dayIndex := map[string]int{}
	for i := 0; i < mobileDays; i++ {
		dayIndex[time.Unix(dayStart(i), 0).In(loc).Format(time.DateOnly)] = i
	}
	dStart := dayStart(0)
	var only []int64
	if !vis.all {
		only = ids
	}
	var days []store.DayState
	var err error
	if vis.all || len(ids) > 0 { // kısıtlı ve monitörsüz kullanıcıda boş liste "tümü" demek olmasın
		if days, err = s.store.DialDays(ctx, only, dStart); err != nil {
			return d, err
		}
	}
	var up, down int64
	{
		for _, b := range days {
			i, ok := dayIndex[time.Unix(b.Time, 0).In(loc).Format(time.DateOnly)]
			if !ok {
				continue
			}
			up, down = up+b.Up, down+b.Down
			d.D30[i] = max(d.D30[i], b.State)
		}
	}
	d.Uptime30d = pctOf(up, down)

	// Olaylar: kesinti dilimi 2, kısmi kesinti ve yavaş yanıt 1; sayı yalnız kesinti.
	spans, err := s.store.IncidentSpans(ctx, dStart)
	if err != nil {
		return d, err
	}
	seen := make(map[int64]bool, len(ids))
	for _, id := range ids {
		seen[id] = true
	}
	since30 := now.Unix() - mobileDays*86400
	for _, sp := range spans {
		if !seen[sp.MonitorID] {
			continue
		}
		lvl := dialWarn
		if sp.Kind == store.IncidentMonitor {
			lvl = dialDown
			if sp.StartedAt >= since30 {
				d.Incidents30d++
			}
		}
		end := sp.ResolvedAt
		if end == 0 || end > now.Unix() {
			end = now.Unix()
		}
		for i := range d.H24 {
			lo := hStart + int64(i)*3600
			if sp.StartedAt < lo+3600 && end >= lo {
				d.H24[i] = max(d.H24[i], lvl)
			}
		}
		for i := range d.D30 {
			lo, hi := dayStart(i), dayStart(i+1)
			if sp.StartedAt < hi && end >= lo {
				d.D30[i] = max(d.D30[i], lvl)
			}
		}
	}

	// Saatlik halka ve 24 saatlik oran (saatlik özet paralel okunur; burada beklenir).
	hourly, err := hourlyFn()
	if err != nil {
		return d, err
	}
	up, down = 0, 0
	for _, id := range ids {
		for _, b := range hourly[id] {
			i := int((b.Time - hStart) / 3600)
			if b.Time < hStart || i >= mobileHours {
				continue
			}
			up, down = up+b.Up, down+b.Down
			d.H24[i] = max(d.H24[i], bucketState(b.Up, b.Down))
		}
	}
	d.Uptime24h = pctOf(up, down)

	c.mu.Lock()
	if c.m == nil {
		c.m = map[string]mobileDialEntry{}
	}
	for k, e := range c.m {
		if now.After(e.until) {
			delete(c.m, k)
		}
	}
	c.m[key] = mobileDialEntry{until: now.Add(mobileDialTTL), v: d}
	c.mu.Unlock()
	return d, nil
}

// mobilePings son kontrollerin yanıt süreleri; başarısız/ölçümsüz kontrol null.
func mobilePings(p []int64) []*int64 {
	out := make([]*int64, len(p))
	for i, v := range p {
		if v >= 0 {
			x := v
			out[i] = &x
		}
	}
	return out
}
