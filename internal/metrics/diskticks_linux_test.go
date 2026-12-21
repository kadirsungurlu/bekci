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
