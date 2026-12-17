package store

// ÜRÜN-103b: CPU iowait ve steal zaman serisi. Ajan Stats.iowait_pct/steal_pct
// gönderiyorsa TimescaleDB tam kipinde server_metrics'in iowait/steal
// sütunlarına yazılır (ajan göndermezse NULL). Var olan server_metrics_10m/_1h/_1d
// özetleri değiştirilmez (yeniden kurmak eski ham verisi silinmiş dönemi
// kaybettirir); ayrı özetler server_cpu_10m/_1h/_1d eklenir. Düz PG/SQLite'ta
// grafik server_stats JSON'undan (Go özetleri) çizilir, sütunlar boş kalır.

import (
	"context"
	"database/sql"
	"fmt"
)

func init() {
	RegisterMigration(97, `
ALTER TABLE server_metrics ADD COLUMN iowait DOUBLE PRECISION;
ALTER TABLE server_metrics ADD COLUMN steal DOUBLE PRECISION;
`)
	tsExtras = append(tsExtras, (*Store).tsServerCPUSplit)
}

// tsServerCPUSplit iowait/steal sürekli özetlerini kurar (idempotent; yalnız TSL).
func (s *Store) tsServerCPUSplit(ctx context.Context, ext string, full bool) error {
	if !full {
		return nil
	}
	done, err := s.tsHas(ctx, "continuous_aggregates", "server_cpu_1d")
	if err != nil || done {
		return err
	}
	tb := func(w int, col string) string {
		return fmt.Sprintf("%s.time_bucket(CAST(%d AS BIGINT), %s)", ext, w, col)
	}
	pol := func(name string, start, end int64, every string) string {
		return fmt.Sprintf(`SELECT %s.add_continuous_aggregate_policy('%s', start_offset => CAST(%d AS BIGINT), end_offset => CAST(%d AS BIGINT), schedule_interval => INTERVAL '%s')`,
			ext, name, start, end, every)
	}
	ret := func(name string, days int64) string {
		return fmt.Sprintf(`SELECT %s.add_retention_policy('%s', drop_after => CAST(%d AS BIGINT))`, ext, name, days*86400)
	}
	cagg := "WITH (timescaledb.continuous, timescaledb.materialized_only = false)"
	// n = iowait'li örnek sayısı; üst özetler ortalamayı bununla ağırlıklandırır.
	up := func(name, from string, w int) string {
		return `CREATE MATERIALIZED VIEW ` + name + ` ` + cagg + ` AS
			SELECT probe_id, ` + tb(w, "bucket") + ` AS bucket, CAST(sum(n) AS BIGINT) AS n,
				sum(iowait_avg * n) / sum(n) AS iowait_avg, sum(steal_avg * n) / sum(n) AS steal_avg
			FROM ` + from + ` GROUP BY 1, 2 WITH NO DATA`
	}
	return s.tsExec(ctx, []string{
		`DROP MATERIALIZED VIEW IF EXISTS server_cpu_1h CASCADE`,
		`DROP MATERIALIZED VIEW IF EXISTS server_cpu_10m CASCADE`,
		`CREATE MATERIALIZED VIEW server_cpu_10m ` + cagg + ` AS
			SELECT probe_id, ` + tb(600, "time") + ` AS bucket, count(iowait) AS n,
				avg(iowait) AS iowait_avg, avg(steal) AS steal_avg
			FROM server_metrics WHERE iowait IS NOT NULL GROUP BY 1, 2 WITH NO DATA`,
		pol("server_cpu_10m", 86400, 600, "5 minutes"),
		ret("server_cpu_10m", 30),
		up("server_cpu_1h", "server_cpu_10m", 3600),
		pol("server_cpu_1h", 3*86400, 3600, "30 minutes"),
		ret("server_cpu_1h", 730),
		up("server_cpu_1d", "server_cpu_1h", 86400),
		pol("server_cpu_1d", 7*86400, 86400, "6 hours"),
		ret("server_cpu_1d", 1825),
	})
}

// cpuSplitSQL [from, to) aralığında kova başına iowait/steal.
func cpuSplitSQL(res int) string {
	if res == ServerRes1 {
		return `SELECT time, iowait, steal FROM server_metrics
			WHERE probe_id = ? AND time >= ? AND time < ? AND iowait IS NOT NULL ORDER BY time`
	}
	table := map[int]string{ServerRes10: "server_cpu_10m", ServerRes60: "server_cpu_1h", ServerRes1440: "server_cpu_1d"}[res]
	return `SELECT bucket, CAST(iowait_avg` + dbl + `, CAST(steal_avg` + dbl + `
		FROM ` + table + ` WHERE probe_id = ? AND bucket >= ? AND bucket < ? ORDER BY bucket`
}

// fillCPUSplit seri kovalarına iowait/steal ekler (at: kova zamanı -> sıra).
func (s *Store) fillCPUSplit(ctx context.Context, out []ServerSeriesRow, at map[int64]int, probeID int64, res int, from, to int64) error {
	rows, err := s.db.QueryContext(ctx, cpuSplitSQL(res), probeID, from, to)
	if err != nil {
		return fmt.Errorf("sunucu iowait serisi: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var t int64
		var io, st sql.NullFloat64
		if err := rows.Scan(&t, &io, &st); err != nil {
			return err
		}
		if i, ok := at[t]; ok {
			out[i].IOWait, out[i].Steal = io, st
		}
	}
	return rows.Err()
}
