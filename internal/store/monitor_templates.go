package store

import (
	"context"
	"database/sql"
	"errors"
)

// 89: izleyici şablonları (ÜRÜN-70). Yeni izleyicide sık seçilen ortak ayarlar
// (tür, aralık, zaman aşımı, tekrar, kanallar, etiketler, konumlar) JSON olarak
// saklanır; formda "Şablondan başla" ile kopyalanır, izleyiciye bağ kalmaz.
// Panel geneli, yedeğe girmez.
func init() {
	RegisterMigration(89, `
CREATE TABLE monitor_templates (
	id          INTEGER PRIMARY KEY,
	name        TEXT    NOT NULL,
	settings    TEXT    NOT NULL DEFAULT '{}',
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
`)
}

// MaxMonitorTemplates paneldeki en fazla izleyici şablonu.
const MaxMonitorTemplates = 100

// MonitorTemplate izleyici şablonu; Settings doğrulanmış JSON nesnesi.
type MonitorTemplate struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Settings  string `json:"-"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

const mtCols = `id, name, settings, created_at, updated_at`

func scanMonitorTemplate(sc interface{ Scan(...any) error }) (MonitorTemplate, error) {
	var t MonitorTemplate
	err := sc.Scan(&t.ID, &t.Name, &t.Settings, &t.CreatedAt, &t.UpdatedAt)
	return t, err
}

// ListMonitorTemplates ada göre sıralı şablonlar.
func (s *Store) ListMonitorTemplates(ctx context.Context) ([]MonitorTemplate, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+mtCols+" FROM monitor_templates ORDER BY LOWER(name), id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MonitorTemplate{}
	for rows.Next() {
		t, err := scanMonitorTemplate(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetMonitorTemplate tek şablon.
func (s *Store) GetMonitorTemplate(ctx context.Context, id int64) (MonitorTemplate, error) {
	t, err := scanMonitorTemplate(s.db.QueryRowContext(ctx, "SELECT "+mtCols+" FROM monitor_templates WHERE id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CountMonitorTemplates şablon sayısı.
func (s *Store) CountMonitorTemplates(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM monitor_templates").Scan(&n)
	return n, err
}

// CreateMonitorTemplate yeni şablon ekler.
func (s *Store) CreateMonitorTemplate(ctx context.Context, t *MonitorTemplate) error {
	return s.db.QueryRowContext(ctx, `INSERT INTO monitor_templates (name, settings, created_at, updated_at)
		VALUES (?, ?, ?, ?) RETURNING id`, t.Name, t.Settings, t.CreatedAt, t.UpdatedAt).Scan(&t.ID)
}

// UpdateMonitorTemplate şablonu değiştirir.
func (s *Store) UpdateMonitorTemplate(ctx context.Context, t MonitorTemplate) error {
	res, err := s.db.ExecContext(ctx, `UPDATE monitor_templates SET name = ?, settings = ?, updated_at = ? WHERE id = ?`,
		t.Name, t.Settings, t.UpdatedAt, t.ID)
	return affectedOne(res, err)
}

// DeleteMonitorTemplate şablonu siler.
func (s *Store) DeleteMonitorTemplate(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM monitor_templates WHERE id = ?", id)
	return affectedOne(res, err)
}
