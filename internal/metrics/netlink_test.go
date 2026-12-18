package metrics

import (
	"os"
	"path/filepath"
	"testing"
)

// ÜRÜN-130: yalnız fiziksel (device) ya da bond ve yönetimsel açık arayüzler;
// operstate down bağlantısız, hız yalnız bağlantı varken.
func TestReadLinks(t *testing.T) {
	dir := t.TempDir()
	mk := func(name, flags, state, speed string, device, bond bool) {
		d := filepath.Join(dir, name)
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
		os.WriteFile(filepath.Join(d, "flags"), []byte(flags+"\n"), 0o644)
		os.WriteFile(filepath.Join(d, "operstate"), []byte(state+"\n"), 0o644)
		os.WriteFile(filepath.Join(d, "speed"), []byte(speed+"\n"), 0o644)
		if device {
			os.MkdirAll(filepath.Join(d, "device"), 0o755)
		}
		if bond {
			os.MkdirAll(filepath.Join(d, "bonding"), 0o755)
		}
	}
	mk("eth0", "0x1003", "up", "1000", true, false)
	mk("eth1", "0x1003", "down", "-1", true, false)
	mk("eth2", "0x1002", "down", "-1", true, false) // yönetimsel kapalı
	mk("bond0", "0x1403", "up", "2000", false, true)
	mk("wg0", "0x91", "unknown", "", false, false) // sanal: device yok
	mk("veth1", "0x1003", "up", "10000", true, false)
	got, err := readLinks(dir, func(n string) bool { return !isVirtualNet(n) })
	if err != nil {
		t.Fatal(err)
	}
	want := []NetLink{{Name: "bond0", Up: true, SpeedMbps: 2000}, {Name: "eth0", Up: true, SpeedMbps: 1000}, {Name: "eth1"}}
	if len(got) != len(want) {
		t.Fatalf("got %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("%d: %+v, beklenen %+v", i, got[i], want[i])
		}
	}
	if _, err := readLinks(filepath.Join(dir, "yok"), func(string) bool { return true }); err == nil {
		t.Fatal("dizin yoksa hata beklenir")
	}
}
