package store

import (
	"context"
	"database/sql"
	"errors"
)

// 84: push gövdesini saklama (ÜRÜN-57). POST /api/push/{token} gövdesinin ilk
// PushOutputMax baytı (UTF-8 temizlenmiş metin) izleyici başına tek satırda
// tutulur: son gövdeli sinyal. Down olayını açan sinyalin gövdesi ayrıca olay
// kaydına (incident_captures) girer. Saklama süresi retention_capture_days.
func init() {
	RegisterMigration(84, `
CREATE TABLE push_outputs (
	monitor_id INTEGER PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
	time       BIGINT NOT NULL,
	up         INTEGER NOT NULL DEFAULT 1,
	body       TEXT NOT NULL,
	size       BIGINT NOT NULL DEFAULT 0,
	truncated  INTEGER NOT NULL DEFAULT 0
);
`)
}

// PushOutputMax saklanan push gövdesinin en fazla boyutu (bayt).
const PushOutputMax = 10 << 10

// PushOutput izleyicinin son gövdeli push sinyali.
type PushOutput struct {
	Time      int64  `json:"time"`
	Up        bool   `json:"up"`
	Body      string `json:"body"`
	Size      int64  `json:"size"`      // alınan toplam boyut (bayt; sınırı aşınca en az sınır+1)
	Truncated bool   `json:"truncated"` // gövde kırpıldı
}

// SavePushOutput izleyicinin son push gövdesini yazar (öncekinin üzerine).
func (s *Store) SavePushOutput(ctx context.Context, monitorID int64, o PushOutput) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO push_outputs (monitor_id, time, up, body, size, truncated) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT (monitor_id) DO UPDATE SET time = excluded.time, up = excluded.up,
			body = excluded.body, size = excluded.size, truncated = excluded.truncated`,
		monitorID, o.Time, boolInt(o.Up), o.Body, o.Size, boolInt(o.Truncated))
	return err
}

// GetPushOutput izleyicinin son push gövdesi; yoksa nil.
func (s *Store) GetPushOutput(ctx context.Context, monitorID int64) (*PushOutput, error) {
	var o PushOutput
	var up, tr int
	err := s.db.QueryRowContext(ctx, `SELECT time, up, body, size, truncated FROM push_outputs WHERE monitor_id = ?`, monitorID).
		Scan(&o.Time, &up, &o.Body, &o.Size, &tr)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	o.Up, o.Truncated = up != 0, tr != 0
	return &o, nil
}

// DeletePushOutputsBefore t'den eski push gövdelerini siler.
func (s *Store) DeletePushOutputsBefore(ctx context.Context, t int64) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM push_outputs WHERE time < ?`, t)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
