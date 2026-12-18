package servers

import (
	"testing"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

func TestRoFSValueAndChanges(t *testing.T) {
	ro := []string{"/data"}
	st := &metrics.Stats{Disks: []metrics.Disk{{Mount: "/", Total: 10, Used: 1}, {Mount: "/data", Total: 10, Used: 1, ReadOnly: true}}, RoMounts: &ro}
	p := pointOf(1, st, nil)
	if v, ok := p.value(MetricRoFS, ""); !ok || v != 1 {
		t.Fatalf("değer %v %v", v, ok)
	}
	if v, ok := p.value(MetricRoFS, "/"); !ok || v != 0 {
		t.Fatalf("süzgeç / : %v %v", v, ok)
	}
	if _, ok := pointOf(1, &metrics.Stats{}, nil).value(MetricRoFS, ""); ok {
		t.Fatal("eski ajan değerlendirilmemeli")
	}
	empty := []string{}
	ok := pointOf(0, &metrics.Stats{Disks: st.Disks, RoMounts: &empty}, nil)
	ev := roChanges(1, ok, p, 5)
	if len(ev) != 1 || ev[0].Kind != EventFSReadOnly || ev[0].Subject != "/data" {
		t.Fatalf("düşme: %+v", ev)
	}
	ev = roChanges(1, p, ok, 6)
	if len(ev) != 1 || ev[0].Kind != EventFSReadWrite {
		t.Fatalf("düzelme: %+v", ev)
	}
	// Bölüm sökülürse düzelme yazılmaz.
	gone := pointOf(0, &metrics.Stats{Disks: st.Disks[:1], RoMounts: &empty}, nil)
	if ev := roChanges(1, p, gone, 7); len(ev) != 0 {
		t.Fatalf("sökülen: %+v", ev)
	}
	if ev := roChanges(1, pointOf(0, &metrics.Stats{}, nil), p, 8); len(ev) != 0 {
		t.Fatalf("önceki bilinmiyor: %+v", ev)
	}
}
