package metrics

import (
	"reflect"
	"testing"
)

func TestWinLinks(t *testing.T) {
	const hw = winIfFlagHardware | winIfFlagConnector
	rows := []winIfRow{
		{Alias: "Ethernet", Type: 6, Flags: hw, Admin: 1, Oper: 1, Media: 1, SpeedBits: 1_000_000_000},
		{Alias: "Ethernet 2", Type: 6, Flags: hw, Admin: 1, Oper: 2, Media: 2, SpeedBits: 1_000_000_000},
		{Alias: "Ethernet", Type: 6, Flags: hw | winIfFlagFilter, Admin: 1, Oper: 1, Media: 1}, // süzgeç katmanı
		{Alias: "Ethernet 3", Type: 6, Flags: hw, Admin: 2, Oper: 2, Media: 2},                 // devre dışı
		{Alias: "vEthernet (Default Switch)", Type: 6, Flags: 0, Admin: 1, Oper: 1, Media: 1},  // sanal
		{Alias: "Wi-Fi", Type: 71, Flags: hw, Admin: 1, Oper: 2, Media: 2},
		{Alias: "Loopback Pseudo-Interface 1", Type: 24, Admin: 1, Oper: 1, Media: 1},
		{Alias: "Takim", Type: 161, Admin: 1, Oper: 1, Media: 1, SpeedBits: ^uint64(0)},
	}
	got := winLinks(rows)
	want := []NetLink{
		{Name: "Ethernet", Up: true, SpeedMbps: 1000},
		{Name: "Ethernet 2"},
		{Name: "Takim", Up: true},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("winLinks = %+v, want %+v", got, want)
	}
}
