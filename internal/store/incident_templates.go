package store

import (
	"context"
	"database/sql"
	"errors"
)

// 76: olay güncellemesi şablonları (ÜRÜN-43). Editörün sık yazdığı başlık +
// aşama + metin üçlüsü; elle olay açarken ve güncelleme yazarken "Şablondan
// doldur" ile forma kopyalanır (olaya bağ kalmaz). Panel geneli, yedeğe girmez.
func init() {
	RegisterMigration(76, `
CREATE TABLE incident_templates (
	id          INTEGER PRIMARY KEY,
	name        TEXT    NOT NULL,
	title       TEXT    NOT NULL DEFAULT '',
	state       TEXT    NOT NULL DEFAULT 'investigating',
	body        TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	updated_at  INTEGER NOT NULL
);
`)
}

// MaxIncidentTemplates paneldeki en fazla şablon.
const MaxIncidentTemplates = 100

// IncidentTemplate olay güncellemesi şablonu.
type IncidentTemplate struct {
	ID        int64  `json:"id"`
	Name      string `json:"name"`
	Title     string `json:"title"`
	State     string `json:"state"`
	Body      string `json:"body"`
	CreatedAt int64  `json:"created_at"`
	UpdatedAt int64  `json:"updated_at"`
}

const itCols = `id, name, title, state, body, created_at, updated_at`

// ListIncidentTemplates ada göre sıralı şablonlar.
func (s *Store) ListIncidentTemplates(ctx context.Context) ([]IncidentTemplate, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+itCols+" FROM incident_templates ORDER BY LOWER(name), id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IncidentTemplate{}
	for rows.Next() {
		var t IncidentTemplate
		if err := rows.Scan(&t.ID, &t.Name, &t.Title, &t.State, &t.Body, &t.CreatedAt, &t.UpdatedAt); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// GetIncidentTemplate tek şablon.
func (s *Store) GetIncidentTemplate(ctx context.Context, id int64) (IncidentTemplate, error) {
	var t IncidentTemplate
	err := s.db.QueryRowContext(ctx, "SELECT "+itCols+" FROM incident_templates WHERE id = ?", id).
		Scan(&t.ID, &t.Name, &t.Title, &t.State, &t.Body, &t.CreatedAt, &t.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return t, ErrNotFound
	}
	return t, err
}

// CountIncidentTemplates şablon sayısı.
func (s *Store) CountIncidentTemplates(ctx context.Context) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM incident_templates").Scan(&n)
	return n, err
}

// CreateIncidentTemplate yeni şablon ekler.
func (s *Store) CreateIncidentTemplate(ctx context.Context, t *IncidentTemplate) error {
	return s.db.QueryRowContext(ctx, `INSERT INTO incident_templates (name, title, state, body, created_at, updated_at)
		VALUES (?, ?, ?, ?, ?, ?) RETURNING id`, t.Name, t.Title, t.State, t.Body, t.CreatedAt, t.UpdatedAt).Scan(&t.ID)
}

// UpdateIncidentTemplate şablonu değiştirir.
func (s *Store) UpdateIncidentTemplate(ctx context.Context, t IncidentTemplate) error {
	res, err := s.db.ExecContext(ctx, `UPDATE incident_templates SET name = ?, title = ?, state = ?, body = ?, updated_at = ? WHERE id = ?`,
		t.Name, t.Title, t.State, t.Body, t.UpdatedAt, t.ID)
	return affectedOne(res, err)
}

// DeleteIncidentTemplate şablonu siler.
func (s *Store) DeleteIncidentTemplate(ctx context.Context, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM incident_templates WHERE id = ?", id)
	return affectedOne(res, err)
}

// affectedOne tek satır etkilenmediyse ErrNotFound.
func affectedOne(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
