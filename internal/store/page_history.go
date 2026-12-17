package store

// Durum sayfası olay geçmişi arşivi (ÜRÜN-93): pencere sınırı olmadan,
// başlangıcı [from, to) aralığına düşen olaylar.

import (
	"context"
	"database/sql"
)

// IncidentsStartedBetween verilen monitörlerin başlangıcı [from, to)
// aralığında olan kesinti olayları (yalnız kind=monitor), yeniden eskiye.
func (s *Store) IncidentsStartedBetween(ctx context.Context, ids []int64, from, to int64, limit int) ([]Incident, error) {
	if len(ids) == 0 {
		return []Incident{}, nil
	}
	q, args := inClause(ids)
	rows, err := s.db.QueryContext(ctx, `
		SELECT i.id, i.monitor_id, m.name, i.started_at, i.resolved_at, i.cause, COALESCE(i.parent_id, 0)
		FROM incidents i JOIN monitors m ON m.id = i.monitor_id
		WHERE i.monitor_id IN (`+q+`) AND i.kind = 'monitor' AND i.started_at >= ? AND i.started_at < ?
		ORDER BY i.started_at DESC LIMIT ?`, append(args, from, to, limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		var in Incident
		var resolved sql.NullInt64
		if err := rows.Scan(&in.ID, &in.MonitorID, &in.MonitorName, &in.StartedAt, &resolved, &in.Cause, &in.ParentID); err != nil {
			return nil, err
		}
		in.ResolvedAt = resolved.Int64
		out = append(out, in)
	}
	return out, rows.Err()
}

// ManualIncidentsStartedBetween sayfanın başlangıcı [from, to) aralığında
// olan elle açılmış olayları, yeniden eskiye.
func (s *Store) ManualIncidentsStartedBetween(ctx context.Context, pageID, from, to int64, limit int) ([]Incident, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT `+incidentCols+incidentFrom+`
		WHERE i.kind = ? AND i.page_id = ? AND i.started_at >= ? AND i.started_at < ?
		ORDER BY i.started_at DESC LIMIT ?`, IncidentManual, pageID, from, to, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Incident{}
	for rows.Next() {
		in, err := scanIncident(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, in)
	}
	return out, rows.Err()
}

// OldestPageIncident sayfanın (monitörleri + elle olayları) en eski olay
// başlangıcı; hiç olay yoksa 0.
func (s *Store) OldestPageIncident(ctx context.Context, ids []int64, pageID int64) (int64, error) {
	var oldest int64
	var v sql.NullInt64
	if err := s.db.QueryRowContext(ctx, `SELECT MIN(started_at) FROM incidents WHERE kind = ? AND page_id = ?`,
		IncidentManual, pageID).Scan(&v); err != nil {
		return 0, err
	}
	oldest = v.Int64
	if len(ids) > 0 {
		q, args := inClause(ids)
		v = sql.NullInt64{}
		if err := s.db.QueryRowContext(ctx, `SELECT MIN(started_at) FROM incidents WHERE kind = 'monitor' AND monitor_id IN (`+q+`)`,
			args...).Scan(&v); err != nil {
			return 0, err
		}
		if v.Valid && (oldest == 0 || v.Int64 < oldest) {
			oldest = v.Int64
		}
	}
	return oldest, nil
}
