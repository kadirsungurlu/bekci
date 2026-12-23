package metrics

import (
	"context"
	"runtime"
	"slices"
	"testing"
	"time"
)

// collectSureli Collect'i ayrı goroutine'de çağırır: toplayıcı kendi kilidini
// yeniden isterse (1.11.0 öncesi roMounts) test asılı kalmaz, düşer.
func collectSureli(t *testing.T, c *Collector) (Sample, bool) {
	t.Helper()
	type sonuc struct {
		s  Sample
		ok bool
	}
	ch := make(chan sonuc, 1)
	go func() {
		s, ok := c.Collect(context.Background())
		ch <- sonuc{s, ok}
	}()
	select {
	case r := <-ch:
		return r.s, r.ok
	case <-time.After(30 * time.Second):
		t.Fatal("Collect dönmedi: toplayıcı kilitlendi")
		return Sample{}, false
	}
}

// fstabFake fstab okuyabilen sahte sistem (Linux kaynağı gibi).
type fstabFake struct {
	*fakeSource
	fstab map[string]bool
}

func (f *fstabFake) fstabRW() map[string]bool { return f.fstab }

func TestCollectRoMounts(t *testing.T) {
	clk := newClock()
	src := &fstabFake{
		fakeSource: &fakeSource{
			mnts:  []mount{{Dev: "8:1", Root: "/", Source: "/dev/sda1", Point: "/", FS: "ext4", RO: true}},
			sizes: map[string][2]uint64{"/": {100, 50}},
		},
		fstab: map[string]bool{"/": true},
	}
	c := newCollector(testOpts(clk), src, "")
	collectSureli(t, c)
	clk.add(time.Minute)
	s, ok := collectSureli(t, c)
	if !ok || s.Stats == nil || s.Stats.RoMounts == nil || !slices.Equal(*s.Stats.RoMounts, []string{"/"}) {
		t.Fatalf("salt okunur bölüm örnekte yok: ok=%v %+v", ok, s.Stats)
	}
}

// TestCollectGercekSistem gerçek kaynakla iki tur: sahte kaynağın içermediği
// isteğe bağlı arayüzler (fstab, lvm, ceph, wg...) de Collect içinden geçer.
func TestCollectGercekSistem(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("yalnız Linux")
	}
	c := NewCollector(Options{InContainer: func() bool { return false }, DockerSocket: "-"})
	collectSureli(t, c)
	time.Sleep(20 * time.Millisecond)
	if s, ok := collectSureli(t, c); !ok || s.Stats == nil || s.Stats.MemTotal == 0 {
		t.Fatalf("örnek yok: ok=%v %+v", ok, s)
	}
}
