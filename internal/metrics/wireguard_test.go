package metrics

import (
	"testing"
	"time"
)

func TestParseWGDump(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	out := "wg0\tPRIVKEY=\tPUBKEYAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAAA=\t51820\toff\n" +
		"wg0\tZpeer1/+xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx=\t(none)\t1.2.3.4:51820\t10.0.0.2/32\t999700\t100\t200\t25\n" +
		"wg0\tApeer2xxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxxx=\t(none)\t(none)\t(none)\t0\t0\t0\toff\n" +
		"bozuk satır\n"
	fs := map[string]time.Time{}
	l := parseWGDump(out, now, fs)
	if len(l) != 2 {
		t.Fatalf("eş sayısı %d: %+v", len(l), l)
	}
	// ada göre sıralı: Apeer2 önce
	if l[0].Peer != "Apeer2xx" || !l[0].Never || l[0].Age != 0 || l[0].Keepalive != 0 || l[0].Allowed != "" {
		t.Fatalf("hiç el sıkışmayan: %+v", l[0])
	}
	if l[1].Name() != "wg0/Zpeer1/+" || l[1].Age != 300 || l[1].Never || l[1].Keepalive != 25 || l[1].RX != 100 || l[1].Allowed != "10.0.0.2/32" {
		t.Fatalf("eş: %+v", l[1])
	}
	// ikinci tur: ilk görülmeden 120 sn sonra yaş artar
	l = parseWGDump(out, now.Add(120*time.Second), fs)
	if l[0].Age != 120 {
		t.Fatalf("ilk görülme yaşı %d", l[0].Age)
	}
	// eş kaldırılınca harita temizlenir
	parseWGDump("", now, fs)
	if len(fs) != 0 {
		t.Fatalf("harita temizlenmedi: %v", fs)
	}
}
