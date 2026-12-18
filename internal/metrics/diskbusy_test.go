package metrics

import (
	"strings"
	"testing"
)

// ÜRÜN-124: /proc/diskstats satırından meşguliyet sayaçları ve iki örnek
// arasında en meşgul disk + en kötü bekleme süresi.
func TestDiskTicks(t *testing.T) {
	line := "   8       0 sda 1000 5 2000 400 3000 7 4000 600 0 900 1000 0 0 0 0"
	c := diskTicks(strings.Fields(line), ioCounter{A: 1})
	if !c.TW || c.N != 4000 || c.W != 1000 || c.T != 900 || c.A != 1 {
		t.Fatalf("sayaçlar: %+v", c)
	}
	if c := diskTicks(strings.Fields("8 0 sda 1 2 3 4 5 6 7 8 9"), ioCounter{}); c.TW {
		t.Fatal("kısa satırda TW olmamalı")
	}
}

func TestDiskBusy(t *testing.T) {
	prev := map[string]ioCounter{
		"sda":  {T: 1000, W: 500, N: 100, TW: true},
		"nvme": {T: 0, W: 0, N: 0, TW: true},
		"sdc":  {T: 5000, W: 0, N: 0, TW: true},
	}
	cur := map[string]ioCounter{
		"sda":  {T: 10000, W: 2500, N: 120, TW: true}, // 9 sn / 10 sn = %90, 2000/20 = 100 ms
		"nvme": {T: 20000, W: 50, N: 50, TW: true},    // %200 -> %100, 1 ms
		"sdc":  {T: 100, W: 0, N: 0, TW: true},        // geri gitti: atlanır
		"sdd":  {T: 9999, TW: true},                   // öncekinde yok
	}
	b, dev, a := diskBusy(prev, cur, 10)
	if b == nil || *b != 100 || dev != "nvme" || a == nil || *a != 100 {
		t.Fatalf("busy=%v dev=%q await=%v", b, dev, a)
	}
	if b, _, a := diskBusy(map[string]ioCounter{"sda": {A: 1}}, map[string]ioCounter{"sda": {A: 2}}, 10); b != nil || a != nil {
		t.Fatal("sayaç yokken nil olmalı")
	}
	if b, _, _ := diskBusy(prev, cur, 0); b != nil {
		t.Fatal("dt=0 nil olmalı")
	}
}
