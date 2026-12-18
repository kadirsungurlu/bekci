package metrics

import "testing"

func TestParseIPMI(t *testing.T) {
	out := `FAN1,4200.000,RPM,ok
FAN2,0.000,RPM,cr
CPU1 Temp,48.000,degrees C,ok
Inlet Temp,41.000,degrees C,unc
12V,11.880,Volts,ok
PS1 Status,0x01,ok
PS2 Status,0x0b,discrete,cr
Chassis Intru,na,discrete,ns
FAN2,1,RPM,ok
bozuk
`
	l := parseIPMI(out)
	if len(l) != 7 {
		t.Fatalf("7 sensör beklenirdi: %+v", l)
	}
	by := map[string]IPMISensor{}
	for _, s := range l {
		by[s.Name] = s
	}
	if s := by["FAN2"]; s.Status != "cr" || !s.Bad() || s.Value == nil || *s.Value != 0 || s.Unit != "RPM" {
		t.Fatalf("FAN2: %+v", s)
	}
	if s := by["Inlet Temp"]; s.Status != "nc" || s.Bad() {
		t.Fatalf("Inlet: %+v", s)
	}
	if s := by["PS2 Status"]; s.Status != "cr" || s.Value != nil {
		t.Fatalf("PS2: %+v", s)
	}
	if s := by["PS1 Status"]; s.Status != "ok" || s.Value != nil {
		t.Fatalf("PS1: %+v", s)
	}
	if _, ok := by["Chassis Intru"]; ok {
		t.Fatal("ns sensörü atlanmalı")
	}
}
