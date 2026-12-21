package metrics

import "testing"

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
