package metrics

import (
	"context"
	"testing"
	"time"
)

type splitSource struct {
	*fakeSource
	iowait, steal float64
}

func (s *splitSource) cpuSplit() (float64, float64, bool) { return s.iowait, s.steal, true }

// ÜRÜN-103: iowait ve steal, CPU ile aynı iki okuma farkından yüzde olur;
// kaynak bölüşüm vermiyorsa alanlar boş kalır.
func TestCPUSplit(t *testing.T) {
	clk := newClock()
	src := &splitSource{fakeSource: &fakeSource{host: Host{Hostname: "h", Threads: 2}, cpuTotal: 1000, cpuBusy: 100}, iowait: 50, steal: 10}
	c := newCollector(testOpts(clk), src, "")
	c.Collect(context.Background())
	clk.add(10 * time.Second)
	src.cpuTotal, src.cpuBusy, src.iowait, src.steal = 1400, 200, 110, 30 // 400'de 60 iowait, 20 steal
	s, ok := c.Collect(context.Background())
	if !ok || s.Stats.IOWait == nil || s.Stats.Steal == nil {
		t.Fatalf("iowait/steal bekleniyordu: %+v", s.Stats)
	}
	if *s.Stats.IOWait != 15 || *s.Stats.Steal != 5 {
		t.Fatalf("iowait %v steal %v", *s.Stats.IOWait, *s.Stats.Steal)
	}

	plain := &fakeSource{host: Host{Hostname: "h", Threads: 2}, cpuTotal: 1000, cpuBusy: 100}
	c2 := newCollector(testOpts(clk), plain, "")
	c2.Collect(context.Background())
	clk.add(10 * time.Second)
	plain.cpuTotal = 1400
	if s, ok := c2.Collect(context.Background()); !ok || s.Stats.IOWait != nil || s.Stats.Steal != nil {
		t.Fatalf("bölüşümsüz kaynakta alan boş olmalı: %+v", s.Stats)
	}
}
