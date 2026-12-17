package metrics

import "testing"

func TestParseProcStat(t *testing.T) {
	line := "1234 (my (odd) proc) S 1 1234 1234 0 -1 4194560 500 0 0 0 150 50 0 0 20 0 3 0 98765 123456789 2560 18446744073709551615\n"
	p, ok := parseProcStat([]byte(line), 4096)
	if !ok {
		t.Fatal("ayrıştırılamadı")
	}
	if p.Name != "my (odd) proc" || p.Ticks != 200 || p.Start != 98765 || p.RSS != 2560*4096 {
		t.Fatalf("yanlış: %+v", p)
	}
	if _, ok := parseProcStat([]byte("9 (z) Z 1 9 9 0 -1 0 0 0 0 0 0 0 0 0 20 0 1 0 5 0 0 0\n"), 4096); ok {
		t.Fatal("zombi atlanmalı")
	}
	if _, ok := parseProcStat([]byte("bozuk"), 4096); ok {
		t.Fatal("bozuk satır kabul edildi")
	}
}

func TestTopProcList(t *testing.T) {
	prev := map[int32]procTick{}
	cur := map[int32]procTick{}
	for i := int32(1); i <= 30; i++ {
		prev[i] = procTick{Name: "p", Ticks: 1000, Start: 1}
		// i. süreç i*10 tık harcadı; bellek ters sırada.
		cur[i] = procTick{Name: "p", Ticks: 1000 + uint64(i)*10, Start: 1, RSS: uint64(31-i) << 20}
	}
	cur[31] = procTick{Name: "yeni", Ticks: 5000, Start: 2, RSS: 1}         // önceki yok: CPU 0
	cur[30] = procTick{Name: "pid yeniden", Ticks: 9000, Start: 9, RSS: 1} // başka süreç
	// 8 çekirdek x 10 sn = 80 sn toplam CPU süresi.
	out := topProcList(prev, cur, 80)
	if len(out) != 20 {
		t.Fatalf("20 süreç beklenirdi: %d", len(out))
	}
	if out[0].PID != 29 || out[0].CPU != 3.63 { // 290 tık = 2,9 sn / 80 sn
		t.Fatalf("ilk süreç: %+v", out[0])
	}
	for _, p := range out {
		if p.PID == 30 || p.PID == 31 {
			if p.CPU != 0 {
				t.Fatalf("yeniden kullanılan/yeni PID için CPU 0 olmalı: %+v", p)
			}
		}
	}
	// İlk okuma: yalnız bellek sıralaması.
	if got := topProcList(nil, cur, 80); len(got) != 10 || got[0].PID != 1 {
		t.Fatalf("yalnız bellek: %d %+v", len(got), got[0])
	}
}
