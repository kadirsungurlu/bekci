package metrics

import (
	"context"
	"os"
	"testing"
	"time"
)

func TestParsePSI(t *testing.T) {
	for _, c := range []struct {
		f    string
		want float64
		ok   bool
	}{
		{"testdata/psi/memory.txt", 12.5, true},
		{"testdata/psi/cpu.txt", 3.4, true},
		{"testdata/psi/bozuk.txt", 0, false},
	} {
		b, err := os.ReadFile(c.f)
		if err != nil {
			t.Fatal(err)
		}
		if v, ok := parsePSI(b); v != c.want || ok != c.ok {
			t.Errorf("%s: %v %v", c.f, v, ok)
		}
	}
	if _, ok := parsePSI(nil); ok {
		t.Error("boş içerik geçerli sayılmamalı")
	}
}

type psiFake struct {
	*fakeSource
}

func (psiFake) psi() (float64, float64, float64, bool, bool, bool) {
	return 1.5, 22, 0, true, true, false
}

// ÜRÜN-117: kaynak PSI veriyorsa örnekte görünür, okunamayan alan boş kalır.
func TestCollectPSI(t *testing.T) {
	clk := newClock()
	src := psiFake{&fakeSource{host: Host{Hostname: "h", Threads: 2}, cpuTotal: 1000, cpuBusy: 100}}
	c := newCollector(testOpts(clk), src, "")
	c.Collect(context.Background())
	clk.add(10 * time.Second)
	src.cpuTotal = 1400
	s, ok := c.Collect(context.Background())
	if !ok || s.Stats.PSICPU == nil || *s.Stats.PSICPU != 1.5 || s.Stats.PSIMem == nil || *s.Stats.PSIMem != 22 || s.Stats.PSIIO != nil {
		t.Fatalf("psi alanları: %+v", s.Stats)
	}
}
