package metrics

import (
	"bytes"
	"cmp"
	"slices"
	"strconv"
)

// MaxProcs örnekte taşınan en çok süreç (en çok CPU kullanan 10 + en çok
// bellek kullanan 10, birleşim).
const (
	MaxProcs = 20
	topProcs = 10
)

// Proc en çok kaynak kullanan süreçlerden biri (anlık). CPU iki örnek
// arasındaki payı makinenin tüm çekirdeklerine göre (%; Stats.CPU ile aynı
// ölçek), Mem yerleşik bellek (RSS, bayt). Panel bu alanı veritabanına
// yazmaz; yalnız son örnekte tutar.
type Proc struct {
	PID  int32   `json:"pid"`
	Name string  `json:"name"`
	CPU  float64 `json:"cpu"`
	Mem  uint64  `json:"mem"`
}

// procTick bir sürecin /proc/<pid>/stat okuması. Ticks utime+stime (saat
// tıkı), Start başlangıç zamanı (aynı PID yeniden kullanılırsa fark atlanır).
type procTick struct {
	Name  string
	Ticks uint64
	Start uint64
	RSS   uint64 // bayt
}

// procSource süreç listesini okuyabilen kaynak (Linux, Windows).
type procSource interface {
	procTicks() (map[int32]procTick, error)
}

// clockTick Linux kullanıcı alanı saat tıkı (USER_HZ); pratikte her yerde 100.
const clockTick = 100.0

// parseProcStat /proc/<pid>/stat satırını ayrıştırır. Komut adı parantez
// içindedir ve boşluk/parantez içerebilir; alanlar son ")" sonrasından okunur.
func parseProcStat(b []byte, pageSize uint64) (procTick, bool) {
	l, r := bytes.IndexByte(b, '('), bytes.LastIndexByte(b, ')')
	if l < 0 || r < l || r+2 >= len(b) {
		return procTick{}, false
	}
	f := bytes.Fields(b[r+2:])
	// f[0] = durum (alan 3); utime 14 -> f[11], stime 15 -> f[12],
	// starttime 22 -> f[19], rss 24 -> f[21].
	if len(f) < 22 || f[0][0] == 'Z' {
		return procTick{}, false
	}
	num := func(i int) uint64 {
		v, _ := strconv.ParseUint(string(f[i]), 10, 64)
		return v
	}
	return procTick{
		Name:  string(b[l+1 : r]),
		Ticks: num(11) + num(12),
		Start: num(19),
		RSS:   num(21) * pageSize,
	}, true
}

// topProcList iki okuma arasından en çok CPU ve bellek kullanan süreçleri
// seçer. cpuDelta makinenin toplam CPU süresindeki artış (saniye, tüm
// çekirdekler). İlk okumada (prev yok) CPU 0 olur, bellek yine sıralanır.
func topProcList(prev, cur map[int32]procTick, cpuDelta float64) []Proc {
	all := make([]Proc, 0, len(cur))
	for pid, c := range cur {
		p := Proc{PID: pid, Name: c.Name, Mem: c.RSS}
		if o, ok := prev[pid]; ok && o.Start == c.Start && c.Ticks >= o.Ticks && cpuDelta > 0 {
			p.CPU = round2(min(100*float64(c.Ticks-o.Ticks)/clockTick/cpuDelta, 100))
		}
		all = append(all, p)
	}
	pick := make(map[int32]bool, MaxProcs)
	out := make([]Proc, 0, MaxProcs)
	add := func(n int) {
		for _, p := range all[:min(n, len(all))] {
			if !pick[p.PID] {
				pick[p.PID] = true
				out = append(out, p)
			}
		}
	}
	slices.SortFunc(all, func(a, b Proc) int {
		return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.Mem, a.Mem), cmp.Compare(a.PID, b.PID))
	})
	if len(all) > 0 && all[0].CPU > 0 {
		add(topProcs)
	}
	slices.SortFunc(all, func(a, b Proc) int {
		return cmp.Or(cmp.Compare(b.Mem, a.Mem), cmp.Compare(a.PID, b.PID))
	})
	add(topProcs)
	slices.SortFunc(out, func(a, b Proc) int {
		return cmp.Or(cmp.Compare(b.CPU, a.CPU), cmp.Compare(b.Mem, a.Mem), cmp.Compare(a.PID, b.PID))
	})
	return out
}
