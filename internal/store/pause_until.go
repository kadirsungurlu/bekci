package store

import (
	"context"
	"time"
)

// 75: süreli duraklatma (ÜRÜN-31). paused_until dolunca monitör kendiliğinden
// yeniden başlar (api/pause_until.go); SetMonitorActive her çağrıda alanı siler.
func init() {
	RegisterMigration(75, `ALTER TABLE monitors ADD COLUMN paused_until BIGINT`)
}

// MaxPauseMin süreli duraklatmanın üst sınırı (30 gün).
const MaxPauseMin = 30 * 24 * 60

// SetMonitorPausedUntil durdurulmuş monitörün yeniden başlama zamanını yazar
// (0 = süresiz). Çalışan monitöre yazılmaz.
func (s *Store) SetMonitorPausedUntil(ctx context.Context, id, until int64) error {
	var v any
	if until > 0 {
		v = until
	}
	res, err := s.db.ExecContext(ctx, "UPDATE monitors SET paused_until = ?, updated_at = ? WHERE id = ? AND active = 0",
		v, time.Now().Unix(), id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// ExpiredPauses süresi dolmuş durdurulmuş monitörler (id, ad).
func (s *Store) ExpiredPauses(ctx context.Context, now int64) ([]Monitor, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT id, name FROM monitors WHERE active = 0 AND paused_until IS NOT NULL AND paused_until <= ? ORDER BY paused_until, id", now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Monitor
	for rows.Next() {
		var m Monitor
		if err := rows.Scan(&m.ID, &m.Name); err != nil {
			return nil, err
		}
		out = append(out, m)
	}
	return out, rows.Err()
}
