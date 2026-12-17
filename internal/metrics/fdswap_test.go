package metrics

import (
	"context"
	"testing"
	"time"
)

func TestParseFileNr(t *testing.T) {
	cases := []struct {
		in        string
		used, max uint64
		ok        bool
	}{
		{"9344\t0\t9223372036854775807\n", 9344, 9223372036854775807, true},
		{"1200 200 10000", 1000, 10000, true},
		{"5 9 100", 5, 100, true}, // kullanılmayan > ayrılan: ayrılan alınır
		{"1 0 0", 0, 0, false},
		{"1 0", 0, 0, false},
		{"a b c", 0, 0, false},
	}
	for _, c := range cases {
		u, m, ok := parseFileNr([]byte(c.in))
		if u != c.used || m != c.max || ok != c.ok {
			t.Errorf("%q: %d %d %v", c.in, u, m, ok)
		}
	}
}

func TestParseVMStatSwap(t *testing.T) {
	in, out, ok := parseVMStatSwap([]byte("nr_free_pages 123\npswpin 42\npswpout 1000\npgfault 9\n"))
	if !ok || in != 42 || out != 1000 {
		t.Fatalf("%d %d %v", in, out, ok)
	}
	if _, _, ok := parseVMStatSwap([]byte("pswpin 1\n")); ok {
		t.Fatal("pswpout yokken ok olmamalı")
	}
	if _, _, ok := parseVMStatSwap([]byte("pswpin x\npswpout 1\n")); ok {
		t.Fatal("bozuk sayı")
	}
}

func TestSwapRates(t *testing.T) {
	in, out, ok := swapRates(100, 200, 400, 260, 30)
	if !ok || in != 10 || out != 2 {
		t.Fatalf("%v %v %v", in, out, ok)
	}
	if _, _, ok := swapRates(100, 200, 50, 260, 30); ok {
		t.Fatal("geri giden sayaç")
	}
}

// fdSwap kaynağı olan toplayıcı ikinci örnekte hız üretir.
type fdSwapFake struct {
	fakeSource
	in, out uint64
}

func (f *fdSwapFake) fdSwap() (uint64, uint64, bool, uint64, uint64, bool) {
	return 500, 1000, true, f.in, f.out, true
}

func TestCollectFDSwap(t *testing.T) {
	clk := newClock()
	src := &fdSwapFake{fakeSource: fakeSource{host: Host{Hostname: "h", Threads: 1}, cpuTotal: 100, mem: memStat{Total: 10, Available: 5}}, in: 1000, out: 2000}
	c := newCollector(testOpts(clk), src, "")
	if _, ok := c.Collect(context.Background()); ok {
		t.Fatal("ilk örnek hazırlık")
	}
	clk.add(10 * time.Second)
	src.in, src.out = 1100, 2500
	s, ok := c.Collect(context.Background())
	if !ok {
		t.Fatal("örnek yok")
	}
	st := s.Stats
	if st.FDPct == nil || *st.FDPct != 50 || st.FDUsed == nil || *st.FDUsed != 500 {
		t.Fatalf("fd %v %v", st.FDPct, st.FDUsed)
	}
	if st.SwapInPS == nil || *st.SwapInPS != 10 || *st.SwapOutPS != 50 {
		t.Fatalf("swap %v %v", st.SwapInPS, st.SwapOutPS)
	}
}
