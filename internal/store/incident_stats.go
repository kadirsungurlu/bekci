package store

import (
	"context"
	"database/sql"
)

// IncidentStats olay listesi süzgecine bağlı özet (ÜRÜN-89): toplam, açık,
// MTTA (ortalama onay süresi) ve MTTR (ortalama düzelme süresi), saniye.
// Bağlı (birleştirilmiş) olaylar ana olayda sayılır, ayrıca girmez.
type IncidentStats struct {
	Total    int                `json:"total"`
	Open     int                `json:"open"`
	Acked    int                `json:"acked"`
	Resolved int                `json:"resolved"`
	MTTASec  int64              `json:"mtta_sec"` // 0: onaylanan olay yok
	MTTRSec  int64              `json:"mttr_sec"` // 0: kapanan olay yok
	Top      []IncidentStatsTop `json:"top"`      // en çok olay çıkaran izleyiciler (en çok 5)
}

type IncidentStatsTop struct {
	MonitorID int64  `json:"monitor_id"`
	Name      string `json:"name"`
	Count     int    `json:"count"`
	DownSec   int64  `json:"down_sec"` // toplam olay süresi (açıklar şimdiye kadar)
}

func (s *Store) IncidentStats(ctx context.Context, f IncidentFilter, now int64) (IncidentStats, error) {
	var st IncidentStats
	f.Before, f.Limit, f.Offset, f.Fold = 0, 0, 0, true
	where, args := incidentWhere(f)
	var mtta, mttr sql.NullFloat64
	err := s.db.QueryRowContext(ctx, `SELECT COUNT(*),
		COALESCE(SUM(CASE WHEN i.resolved_at IS NULL THEN 1 ELSE 0 END), 0),
		COALESCE(SUM(CASE WHEN i.acked_at IS NOT NULL THEN 1 ELSE 0 END), 0),
		CAST(AVG(CASE WHEN i.acked_at IS NOT NULL AND i.acked_at >= i.started_at THEN i.acked_at - i.started_at END) AS DOUBLE PRECISION),
		CAST(AVG(CASE WHEN i.resolved_at IS NOT NULL AND i.resolved_at >= i.started_at THEN i.resolved_at - i.started_at END) AS DOUBLE PRECISION)`+
		incidentFrom+where, args...).Scan(&st.Total, &st.Open, &st.Acked, &mtta, &mttr)
	if err != nil {
		return st, err
	}
	st.Resolved = st.Total - st.Open
	if mtta.Valid {
		st.MTTASec = int64(mtta.Float64 + 0.5)
	}
	if mttr.Valid {
		st.MTTRSec = int64(mttr.Float64 + 0.5)
	}
	rows, err := s.db.QueryContext(ctx, `SELECT i.monitor_id, COALESCE(MAX(m.name), ''), COUNT(*),
		COALESCE(SUM(COALESCE(i.resolved_at, ?) - i.started_at), 0)`+incidentFrom+where+
		` AND i.monitor_id IS NOT NULL AND i.monitor_id > 0 GROUP BY i.monitor_id ORDER BY COUNT(*) DESC, i.monitor_id LIMIT 5`,
		append([]any{now}, args...)...)
	if err != nil {
		return st, err
	}
	defer rows.Close()
	st.Top = []IncidentStatsTop{}
	for rows.Next() {
		var t IncidentStatsTop
		if err := rows.Scan(&t.MonitorID, &t.Name, &t.Count, &t.DownSec); err != nil {
			return st, err
		}
		st.Top = append(st.Top, t)
	}
	return st, rows.Err()
}
