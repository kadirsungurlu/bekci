package store

import (
	"context"
	"math"
	"testing"
	"time"
)

// ÜRÜN-103b: iowait/steal sütunları ve özetleri (Timescale tam kipte seri;
// diğer kiplerde sütun var, seri nil).
func TestServerCPUSplitSeries(t *testing.T) {
	ctx := context.Background()
	for mode, s := range checkStores(t) {
		t.Run(mode+"-"+string(s.DBMode()), func(t *testing.T) {
			id := secServer(t, s, "cpusplit")
			base := time.Date(2026, 11, 10, 8, 0, 0, 0, time.UTC).Unix()
			samples := []string{
				`{"cpu":10,"iowait_pct":20,"steal_pct":1}`,
				`{"cpu":10}`, // eski ajan: sütun NULL, ortalamaya girmez
				`{"cpu":10,"iowait_pct":40,"steal_pct":3}`,
			}
			for i, d := range samples {
				ts := base + int64(i)*60
				if _, err := s.SaveServerSample(ctx, ServerSample{ProbeID: id, Time: ts, At: ts, Data: []byte(d)}); err != nil {
					t.Fatal(err)
				}
			}
			raw, err := s.ServerSeries(ctx, id, ServerRes1, base, base+3600)
			if err != nil {
				t.Fatal(err)
			}
			hour, err := s.ServerSeries(ctx, id, ServerRes60, base, base+3600)
			if err != nil {
				t.Fatal(err)
			}
			if s.DBMode() != DBModeTimescale {
				if raw != nil || hour != nil {
					t.Fatalf("sütunlu seri yalnız Timescale: %v %v", raw, hour)
				}
				var n int
				if err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM server_metrics WHERE iowait IS NULL AND steal IS NULL").Scan(&n); err != nil {
					t.Fatalf("sütun yok: %v", err)
				}
				return
			}
			if len(raw) != 3 || !raw[0].IOWait.Valid || raw[0].IOWait.Float64 != 20 || raw[1].IOWait.Valid || raw[2].Steal.Float64 != 3 {
				t.Fatalf("ham: %+v", raw)
			}
			if len(hour) != 1 || !hour[0].IOWait.Valid || math.Abs(hour[0].IOWait.Float64-30) > 1e-9 || math.Abs(hour[0].Steal.Float64-2) > 1e-9 {
				t.Fatalf("saatlik: %+v", hour)
			}
			day, err := s.ServerSeries(ctx, id, ServerRes1440, base-8*3600, base+86400)
			if err != nil || len(day) != 1 || math.Abs(day[0].IOWait.Float64-30) > 1e-9 {
				t.Fatalf("günlük: %+v %v", day, err)
			}
		})
	}
}
