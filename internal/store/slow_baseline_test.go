package store

import (
	"context"
	"testing"
	"time"
)

// Sapma tabanı: son 7 günün yalnız aynı saati (UTC) sayılır; süren saat,
// diğer saatler ve 7 günden eskisi dışarıda; az ölçümde -1.
func TestSlowBaseline(t *testing.T) {
	s := openTest(t)
	ctx := context.Background()
	m := newMonitor(t, s, "sapma")
	now := time.Now().Unix()
	now = now - now%3600 + 1800 // saatin ortası
	beat := func(at, ms int64) {
		if err := s.RecordBeat(ctx, BeatUpdate{Beat: Beat{MonitorID: m.ID, Time: at, Status: StatusUp, PingMs: ms}}); err != nil {
			t.Fatal(err)
		}
	}
	if b, err := s.SlowBaseline(ctx, m.ID, now); err != nil || b != -1 {
		t.Fatalf("veri yokken -1 bekleniyordu: %d %v", b, err)
	}
	cur := now - now%3600
	for d := int64(1); d <= 3; d++ {
		for i := int64(0); i < 10; i++ {
			beat(cur-d*86400+i*60, 40) // aynı saat: 30-50 kovası
		}
		beat(cur-d*86400-3600, 5000) // önceki saat: sayılmaz
	}
	for i := int64(0); i < 10; i++ {
		beat(cur-8*86400+i*60, 9000) // 7 günden eski
		beat(cur+i, 9000)            // süren saat
	}
	if s.tsFull() {
		if _, err := s.db.ExecContext(ctx, "CALL "+s.tsExt+".refresh_continuous_aggregate('stats_hourly_ts', NULL, CAST(? AS BIGINT))", cur+3600); err != nil {
			t.Fatal(err)
		}
	}
	b, err := s.SlowBaseline(ctx, m.ID, now)
	if err != nil || b < 30 || b > 50 {
		t.Fatalf("taban 30-50 ms bekleniyordu: %d %v", b, err)
	}
}
