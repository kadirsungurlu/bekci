package metrics

import (
	"slices"
	"testing"
)

func TestParseMountinfoRO(t *testing.T) {
	data := "29 1 8:1 / / rw,relatime shared:1 - ext4 /dev/sda1 rw,errors=remount-ro\n" +
		"30 29 8:2 / /data rw,relatime shared:2 - ext4 /dev/sda2 ro,errors=remount-ro\n" +
		"31 29 8:3 / /yedek ro,relatime shared:3 - xfs /dev/sda3 ro\n" +
		"32 29 7:0 / /snap/core ro,nodev - squashfs /dev/loop0 ro\n"
	ms := parseMountinfo(data, "")
	got := map[string]bool{}
	for _, m := range ms {
		got[m.Point] = m.RO
	}
	want := map[string]bool{"/": false, "/data": true, "/yedek": true, "/snap/core": true}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s RO=%v, beklenen %v", k, got[k], v)
		}
	}
}

func TestParseFstabRW(t *testing.T) {
	f := parseFstabRW(`# yorum
UUID=1 / ext4 defaults,errors=remount-ro 0 1
UUID=2 /data xfs noatime 0 2
UUID=3 /yedek ext4 ro 0 2
UUID=4 none swap sw 0 0
/dev/sr0 /media/cd iso9660 user,noauto 0 0
UUID=5 /usb ext4 noauto 0 0
UUID=6 /arsiv\040eski ext4
`)
	for _, m := range []string{"/", "/data", "/arsiv eski"} {
		if !f[m] {
			t.Errorf("%s rw olmalı", m)
		}
	}
	for _, m := range []string{"/yedek", "none", "/media/cd", "/usb"} {
		if f[m] {
			t.Errorf("%s rw olmamalı", m)
		}
	}
}

func TestRoMounts(t *testing.T) {
	c := &Collector{}
	fstab := map[string]bool{"/": true}
	// İlk örnek: / fstab'da rw ama ro -> sayılır; /data ilk kez ro görülüyor
	// (fstab'da yok) -> kasıtlı sayılır; ISO hiç sayılmaz.
	d := []Disk{{Mount: "/", ReadOnly: true}, {Mount: "/data", ReadOnly: true}, {Mount: "/cd", FS: "iso9660", ReadOnly: true}, {Mount: "/var"}}
	if got := c.roMounts(d, fstab); !slices.Equal(got, []string{"/"}) {
		t.Fatalf("ilk: %v", got)
	}
	// /var rw görülmüştü, şimdi ro -> sayılır.
	d[3].ReadOnly = true
	if got := c.roMounts(d, fstab); !slices.Equal(got, []string{"/", "/var"}) {
		t.Fatalf("ikinci: %v", got)
	}
	// Düzeldi.
	if got := c.roMounts([]Disk{{Mount: "/"}, {Mount: "/var"}}, fstab); len(got) != 0 {
		t.Fatalf("düzelme: %v", got)
	}
}
