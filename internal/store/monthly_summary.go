package store

import "context"

// Aylık uptime özeti (ÜRÜN-39, ücretsiz): bir dönemin izleyici başına
// sayıları ve kesinti olayları. Pro SLA raporu ayrı (zamanlama, CSV/PDF).

// MonthStat bir izleyicinin dönem içi sayıları.
type MonthStat struct {
	MonitorID int64
	Up, Down  int64
	Incidents int   // dönemde başlayan monitör kesintisi
	DownSec   int64 // kesinti süresi (dönemle kırpılmış)
}

// MonthlyStats [from, to) aralığı için izleyici başına sayılar. Saatlik
// özetlerden okunur (from/to saat başına yuvarlanmış olmalı).
func (s *Store) MonthlyStats(ctx context.Context, from, to int64) (map[int64]*MonthStat, error) {
	out := map[int64]*MonthStat{}
	get := func(id int64) *MonthStat {
		m := out[id]
		if m == nil {
			m = &MonthStat{MonitorID: id}
			out[id] = m
		}
		return m
	}
	rows, err := s.db.QueryContext(ctx,
		"SELECT monitor_id, SUM(up), SUM(down) FROM stats_hourly WHERE bucket >= ? AND bucket < ? GROUP BY monitor_id",
		from, to)
	if err != nil {
		return nil, err
	}
	for rows.Next() {
		var id, up, down int64
		if err := rows.Scan(&id, &up, &down); err != nil {
			rows.Close()
			return nil, err
		}
		m := get(id)
		m.Up, m.Down = up, down
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	rows, err = s.db.QueryContext(ctx,
		`SELECT monitor_id, started_at, COALESCE(resolved_at, 0) FROM incidents
		 WHERE kind = ? AND monitor_id IS NOT NULL AND started_at < ? AND (resolved_at IS NULL OR resolved_at > ?)`,
		IncidentMonitor, to, from)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id, st, rs int64
		if err := rows.Scan(&id, &st, &rs); err != nil {
			return nil, err
		}
		m := get(id)
		if st >= from {
			m.Incidents++
		}
		a, b := max(st, from), rs
		if b == 0 || b > to {
			b = to
		}
		if b > a {
			m.DownSec += b - a
		}
	}
	return out, rows.Err()
}
