package store

import (
	"context"
	"fmt"
	"strings"
)

// Yanıt süresi sapması (ÜRÜN-23) ------------------------------------------------------

func init() {
	RegisterMigration(69, `ALTER TABLE monitors ADD COLUMN slow_factor REAL NOT NULL DEFAULT 0;
ALTER TABLE monitors ADD COLUMN slow_min_ms INTEGER NOT NULL DEFAULT 0`)
}

// SlowBaselineMinPings tabanın geçerli sayılması için gereken en az ölçüm.
const SlowBaselineMinPings = 20

// SlowBaseline monitörün son 7 gününde, now'ın günün saatiyle (UTC) aynı
// saatlerdeki gecikme p95'i (saatlik özetin histogramından; bugünün süren
// saati hariç). Yeterli ölçüm yoksa ya da histogram eski dönemdeyse -1.
func (s *Store) SlowBaseline(ctx context.Context, monitorID, now int64) (int64, error) {
	n := len(PingBounds) + 1
	cols := make([]string, n)
	for k := range cols {
		cols[k] = fmt.Sprintf("COALESCE(CAST(SUM(h%02d) AS BIGINT), 0)", k)
	}
	counts := make([]int64, n)
	dest := make([]any, n, n+1)
	for k := range counts {
		dest[k] = &counts[k]
	}
	var pings int64
	dest = append(dest, &pings)
	cur := now - now%3600
	err := s.db.QueryRowContext(ctx, "SELECT "+strings.Join(cols, ", ")+", COALESCE(CAST(SUM(ping_count) AS BIGINT), 0)"+
		" FROM stats_hourly WHERE monitor_id = ? AND bucket >= ? AND bucket < ? AND bucket % 86400 = ?",
		monitorID, cur-7*86400, cur, cur%86400).Scan(dest...)
	if err != nil {
		return -1, err
	}
	var hist int64
	for _, c := range counts {
		hist += c
	}
	if hist < SlowBaselineMinPings || hist*10 < pings*9 {
		return -1, nil
	}
	return histPercentile(counts, 0.95), nil
}
