package servers

import "testing"

func TestLite(t *testing.T) {
	// 24 saat, dakikalık 1440 nokta -> en çok 96 kova
	s := Series{Range: "24h", From: 0, To: 86400, Interval: 60}
	for i := range 1440 {
		temp := float64(40 + i%3)
		s.Points = append(s.Points, Point{T: int64(i * 60), CPU: float64(i % 15), CPUMax: float64(i%15) + 1,
			MemUsed: 50, MemTotal: 100, DiskPct: 30, NetRxBps: float64(i % 15), Temp: &temp})
	}
	l := Lite(s, LiteMaxPoints)
	if len(l.Points) != 96 || l.Interval != 900 {
		t.Fatalf("nokta %d, kova %d", len(l.Points), l.Interval)
	}
	p := l.Points[0]
	if p.CPU != 7 || p.CPUMax != 15 || p.Mem != 50 || p.MemMax != 50 || p.RxMax != 14 || p.Rx != 7 || *p.TempMax != 42 || *p.Temp != 41 {
		t.Fatalf("kova: %+v", p)
	}
	// boşluk korunur: yalnız ilk ve son saat
	g := Series{Range: "24h", From: 0, To: 86400, Interval: 60}
	g.Points = []Point{{T: 0, CPU: 1}, {T: 86340, CPU: 3}}
	if l := Lite(g, LiteMaxPoints); len(l.Points) != 2 || l.Points[1].T != 86340 || l.Points[0].Temp != nil {
		t.Fatalf("boşluk: %+v", l.Points)
	}
	// az nokta: kova genişliği aralık kalır
	k := Series{Range: "1h", From: 0, To: 3600, Interval: 60, Points: []Point{{T: 0}, {T: 60}}}
	if l := Lite(k, LiteMaxPoints); len(l.Points) != 2 || l.Interval != 60 {
		t.Fatalf("1h: %+v", l)
	}
}
