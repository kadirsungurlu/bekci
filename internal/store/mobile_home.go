package store

import (
	"context"
	"strconv"
)

// IncidentSpan bir monitör olayının zaman aralığı (mobil kadran için).
type IncidentSpan struct {
	MonitorID  int64
	Kind       string
	StartedAt  int64
	ResolvedAt int64 // 0: sürüyor
}

// IncidentSpans since'den sonra süren ya da başlamış monitör olayları
// (monitor, partial, degraded). Sunucu, mesh ve elle açılan olaylar hariç.
func (s *Store) IncidentSpans(ctx context.Context, since int64) ([]IncidentSpan, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT monitor_id, kind, started_at, COALESCE(resolved_at, 0) FROM incidents
		WHERE kind IN (?, ?, ?) AND COALESCE(monitor_id, 0) > 0 AND (resolved_at IS NULL OR resolved_at = 0 OR resolved_at >= ?)`,
		IncidentMonitor, IncidentPartial, IncidentDegraded, since)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IncidentSpan{}
	for rows.Next() {
		var sp IncidentSpan
		if err := rows.Scan(&sp.MonitorID, &sp.Kind, &sp.StartedAt, &sp.ResolvedAt); err != nil {
			return nil, err
		}
		out = append(out, sp)
	}
	return out, rows.Err()
}

// DayState günlük kadran dilimi: monitörlerin o günkü en kötü durumu
// (-1 veri yok, 0 temiz, 1 kısmi, 2 kesinti) ve toplam kontrol sayıları.
type DayState struct {
	Time     int64
	State    int
	Up, Down int64
}

// DialDays since'den itibaren yerel günlere göre kadran dilimleri; ids boşsa
// tüm monitörler. Monitör başına satır taşınmaz, gün başına tek satır döner.
func (s *Store) DialDays(ctx context.Context, ids []int64, since int64) ([]DayState, error) {
	key := "dialdays:" + strconv.FormatInt(since, 10)
	cond, args := "1 = 1", []any(nil)
	if len(ids) > 0 {
		q, a := inClause(ids)
		cond, args = "monitor_id IN ("+q+")", a
		key = ""
	}
	run := func() ([]DayState, error) {
		inner, qargs := s.dailySQL(cond, args, since)
		rows, err := s.db.QueryContext(ctx, `SELECT bucket, MAX(CASE WHEN up + down = 0 THEN -1 WHEN down = 0 THEN 0 WHEN up = 0 THEN 2 ELSE 1 END),
			SUM(up), SUM(down) FROM (`+inner+`) d GROUP BY bucket ORDER BY bucket`, qargs...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		out := []DayState{}
		for rows.Next() {
			var d DayState
			if err := rows.Scan(&d.Time, &d.State, &d.Up, &d.Down); err != nil {
				return nil, err
			}
			out = append(out, d)
		}
		return out, rows.Err()
	}
	if key == "" {
		return run()
	}
	return tsCached(s, key, run)
}
