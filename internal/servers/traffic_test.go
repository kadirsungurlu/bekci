package servers

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

func TestTrafficMonth(t *testing.T) {
	e := newTestEnv(t)
	ctx := context.Background()
	// Saat 2026-09-27 10:00 UTC; ayın 1'inden beri 100 kova (10 dk), alınan
	// i*10 bayt/sn (i=1..100), gönderilen sabit 50.
	start := time.Date(2026, 9, 1, 0, 0, 0, 0, time.UTC).Unix()
	for i := 1; i <= 100; i++ {
		data := fmt.Sprintf(`{"net_rx_bps":%d,"net_tx_bps":50}`, i*10)
		if err := e.st.UpsertServerStats(ctx, e.probe.ID, store.ServerRes10, start+int64(i-1)*600, []byte(data)); err != nil {
			t.Fatal(err)
		}
	}
	// Önceki ayın kovası sayılmaz.
	if err := e.st.UpsertServerStats(ctx, e.probe.ID, store.ServerRes10, start-600, []byte(`{"net_rx_bps":1e9}`)); err != nil {
		t.Fatal(err)
	}
	m, ok := ParseMonth("", e.clock)
	if !ok || m.Unix() != start {
		t.Fatalf("ay %v %v", m, ok)
	}
	tr, err := e.svc.Traffic(ctx, e.probe.ID, m)
	if err != nil {
		t.Fatal(err)
	}
	if tr.Res != 10 || tr.Buckets != 100 || tr.Month != "2026-09" {
		t.Fatalf("%+v", tr)
	}
	if tr.RxBytes != 5050*10*600 || tr.TxBytes != 100*50*600 {
		t.Fatalf("toplam %v %v", tr.RxBytes, tr.TxBytes)
	}
	if tr.RxP95 != 950 || tr.RxMax != 1000 || tr.TxP95 != 50 || tr.P95 != 950 {
		t.Fatalf("yüzdelik %+v", tr)
	}
	if tr.Coverage <= 0 || tr.Coverage > 0.03 {
		t.Fatalf("kapsama %v", tr.Coverage)
	}
	// Eski ay saatlik kovadan okunur; gelecek ay ve bozuk biçim reddedilir.
	old, _ := ParseMonth("2026-06", e.clock)
	if tr, err := e.svc.Traffic(ctx, e.probe.ID, old); err != nil || tr.Res != 60 || tr.Buckets != 0 || tr.RxBytes != 0 {
		t.Fatalf("eski ay %+v %v", tr, err)
	}
	for _, v := range []string{"2026-10", "2026-13", "abc"} {
		if _, ok := ParseMonth(v, e.clock); ok {
			t.Fatalf("%s kabul edildi", v)
		}
	}
}
