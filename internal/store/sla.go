package store

import (
	"context"
	"database/sql"
	"errors"
)

// İzleyici başına SLA hedefi (ÜRÜN-48) ----------------------------------------------
//
// Hedef ayrı tabloda (monitör satırı, kopya/içe aktarma yolları değişmesin).
// Hata bütçesi okumada saatlik özetten hesaplanır; saklanan yalnız hedef ve pencere.

func init() {
	RegisterMigration(78, `
CREATE TABLE monitor_sla (
	monitor_id  INTEGER NOT NULL PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
	target      DOUBLE PRECISION NOT NULL,
	window_days INTEGER NOT NULL DEFAULT 30,
	updated_at  INTEGER NOT NULL
);
`)
}

// SLA sınırları: hedef yüzde (90-99.999), pencere gün (7/30/90).
const (
	SLAMinTarget = 90.0
	SLAMaxTarget = 99.999
)

// SLAWindowOK pencere gün sayısı geçerli mi.
func SLAWindowOK(d int) bool { return d == 7 || d == 30 || d == 90 }

// MonitorSLA monitörün SLA hedefi.
type MonitorSLA struct {
	Target     float64
	WindowDays int
}

// MonitorSLA kayıtlı hedefi döner; yoksa nil.
func (s *Store) MonitorSLA(ctx context.Context, monitorID int64) (*MonitorSLA, error) {
	var v MonitorSLA
	err := s.db.QueryRowContext(ctx, "SELECT target, window_days FROM monitor_sla WHERE monitor_id = ?", monitorID).
		Scan(&v.Target, &v.WindowDays)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &v, nil
}

// AllMonitorSLAs kayıtlı bütün hedefler (monitör kimliğine göre).
func (s *Store) AllMonitorSLAs(ctx context.Context) (map[int64]MonitorSLA, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT monitor_id, target, window_days FROM monitor_sla")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[int64]MonitorSLA{}
	for rows.Next() {
		var id int64
		var v MonitorSLA
		if err := rows.Scan(&id, &v.Target, &v.WindowDays); err != nil {
			return nil, err
		}
		out[id] = v
	}
	return out, rows.Err()
}

// SetMonitorSLA hedefi yazar; target 0 ise siler.
func (s *Store) SetMonitorSLA(ctx context.Context, monitorID int64, target float64, windowDays int, now int64) error {
	if target == 0 {
		_, err := s.db.ExecContext(ctx, "DELETE FROM monitor_sla WHERE monitor_id = ?", monitorID)
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO monitor_sla (monitor_id, target, window_days, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (monitor_id) DO UPDATE SET target = excluded.target, window_days = excluded.window_days, updated_at = excluded.updated_at`,
		monitorID, target, windowDays, now)
	return err
}

// MonitorUpDown since'den itibaren (saat başına yukarı yuvarlanır) başarılı ve
// başarısız denetim sayıları (saatlik özetten).
func (s *Store) MonitorUpDown(ctx context.Context, monitorID int64, since int64) (up, down int64, err error) {
	var u, d sql.NullInt64
	err = s.db.QueryRowContext(ctx,
		"SELECT CAST(SUM(up) AS BIGINT), CAST(SUM(down) AS BIGINT) FROM stats_hourly WHERE monitor_id = ? AND bucket >= ?",
		monitorID, hourCeil(since)).Scan(&u, &d)
	return u.Int64, d.Int64, err
}
