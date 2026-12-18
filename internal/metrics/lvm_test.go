package metrics

import "testing"

func TestParseLVS(t *testing.T) {
	out := `  pve|data|twi-aotz--|1073741824|91.25|4.10
  pve|root|-wi-ao----|10737418240||
  pve|vm-100-disk-0|Vwi-aotz--|34359738368|12.00|
  vg1|pool|twi-aotz--|5368709120|10,50|97.00
  vg1|kapali|twi---tz--|5368709120||
bozuk satir
`
	l := parseLVS(out)
	if len(l) != 2 {
		t.Fatalf("2 havuz bekleniyordu: %+v", l)
	}
	if l[0].Name != "pve/data" || l[0].Data != 91.25 || l[0].Meta != 4.1 || l[0].Size != 1073741824 || l[0].Pct() != 91.25 {
		t.Fatalf("pve/data: %+v", l[0])
	}
	if l[1].Name != "vg1/pool" || l[1].Data != 10.5 || l[1].Pct() != 97 {
		t.Fatalf("vg1/pool: %+v", l[1])
	}
	if parseLVS("") != nil {
		t.Fatal("boş çıktı nil olmalı")
	}
}
