package store

import (
	"context"
	"database/sql"
	"errors"
)

// 64: olay iç notları ve olay sonrası (postmortem) metni (ÜRÜN-9).
//
//   - incident_notes: ekibin kendi arasındaki notlar; yalnız editör ve
//     yönetici görür, genel durum sayfasına, bildirimlere ve RSS'e çıkmaz.
//   - incident_postmortems: olay başına tek Markdown metni; published açıksa
//     olayın göründüğü genel durum sayfalarında olayın altında yayınlanır.
//
// Ayrı tablolar: incidents satırını okuyan çok sayıda sorgu değişmesin.
func init() {
	RegisterMigration(64, `
CREATE TABLE incident_notes (
	id          INTEGER PRIMARY KEY,
	incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	time        INTEGER NOT NULL,
	body        TEXT    NOT NULL,
	user_id     INTEGER,
	username    TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX incident_notes_incident ON incident_notes(incident_id, time);

CREATE TABLE incident_postmortems (
	incident_id INTEGER PRIMARY KEY REFERENCES incidents(id) ON DELETE CASCADE,
	body        TEXT    NOT NULL DEFAULT '',
	published   INTEGER NOT NULL DEFAULT 0,
	updated_at  INTEGER NOT NULL,
	updated_by  TEXT    NOT NULL DEFAULT ''
);
`)
}

// IncidentNote olaya yazılmış iç not.
type IncidentNote struct {
	ID         int64  `json:"id"`
	IncidentID int64  `json:"incident_id"`
	Time       int64  `json:"time"`
	Body       string `json:"body"`
	UserID     int64  `json:"user_id,omitempty"`
	Username   string `json:"username,omitempty"`
}

// Postmortem olay sonrası metni. Kayıt yoksa boş değer (Body "").
type Postmortem struct {
	Body      string `json:"body"`
	Published bool   `json:"published"`
	UpdatedAt int64  `json:"updated_at,omitempty"`
	UpdatedBy string `json:"updated_by,omitempty"`
}

func incidentExists(ctx context.Context, q interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
}, id int64) error {
	var one int
	err := q.QueryRowContext(ctx, "SELECT 1 FROM incidents WHERE id = ?", id).Scan(&one)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	return err
}

// AddIncidentNote notu yazar; olay yoksa ErrNotFound.
func (s *Store) AddIncidentNote(ctx context.Context, n *IncidentNote) error {
	return s.tx(ctx, func(tx *Tx) error {
		if err := incidentExists(ctx, tx, n.IncidentID); err != nil {
			return err
		}
		var err error
		n.ID, err = insertID(ctx, tx, `INSERT INTO incident_notes (incident_id, time, body, user_id, username) VALUES (?, ?, ?, ?, ?)`,
			n.IncidentID, n.Time, n.Body, nullInt(n.UserID), n.Username)
		return err
	})
}

// IncidentNotes olayın notları, yeniden eskiye.
func (s *Store) IncidentNotes(ctx context.Context, incidentID int64) ([]IncidentNote, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, incident_id, time, body, user_id, username FROM incident_notes
		WHERE incident_id = ? ORDER BY time DESC, id DESC`, incidentID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []IncidentNote{}
	for rows.Next() {
		var n IncidentNote
		var uid sql.NullInt64
		if err := rows.Scan(&n.ID, &n.IncidentID, &n.Time, &n.Body, &uid, &n.Username); err != nil {
			return nil, err
		}
		n.UserID = uid.Int64
		out = append(out, n)
	}
	return out, rows.Err()
}

// GetIncidentNote tek not; olaya ait değilse ErrNotFound.
func (s *Store) GetIncidentNote(ctx context.Context, incidentID, noteID int64) (IncidentNote, error) {
	var n IncidentNote
	var uid sql.NullInt64
	err := s.db.QueryRowContext(ctx, `SELECT id, incident_id, time, body, user_id, username FROM incident_notes
		WHERE id = ? AND incident_id = ?`, noteID, incidentID).Scan(&n.ID, &n.IncidentID, &n.Time, &n.Body, &uid, &n.Username)
	if errors.Is(err, sql.ErrNoRows) {
		return n, ErrNotFound
	}
	n.UserID = uid.Int64
	return n, err
}

// DeleteIncidentNote notu siler; yoksa ErrNotFound.
func (s *Store) DeleteIncidentNote(ctx context.Context, incidentID, noteID int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM incident_notes WHERE id = ? AND incident_id = ?", noteID, incidentID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// GetPostmortem olay sonrası metni; kayıt yoksa boş Postmortem.
func (s *Store) GetPostmortem(ctx context.Context, incidentID int64) (Postmortem, error) {
	var p Postmortem
	var pub int
	err := s.db.QueryRowContext(ctx, `SELECT body, published, updated_at, updated_by FROM incident_postmortems WHERE incident_id = ?`,
		incidentID).Scan(&p.Body, &pub, &p.UpdatedAt, &p.UpdatedBy)
	if errors.Is(err, sql.ErrNoRows) {
		return Postmortem{}, nil
	}
	p.Published = pub != 0
	return p, err
}

// SetPostmortem metni yazar ya da günceller; boş metin kaydı siler. Olay
// yoksa ErrNotFound.
func (s *Store) SetPostmortem(ctx context.Context, incidentID int64, p Postmortem) error {
	return s.tx(ctx, func(tx *Tx) error {
		if err := incidentExists(ctx, tx, incidentID); err != nil {
			return err
		}
		if p.Body == "" {
			_, err := tx.ExecContext(ctx, "DELETE FROM incident_postmortems WHERE incident_id = ?", incidentID)
			return err
		}
		pub := 0
		if p.Published {
			pub = 1
		}
		_, err := tx.ExecContext(ctx, `INSERT INTO incident_postmortems (incident_id, body, published, updated_at, updated_by) VALUES (?, ?, ?, ?, ?)
			ON CONFLICT (incident_id) DO UPDATE SET body = excluded.body, published = excluded.published,
			updated_at = excluded.updated_at, updated_by = excluded.updated_by`,
			incidentID, p.Body, pub, p.UpdatedAt, p.UpdatedBy)
		return err
	})
}

// PublishedPostmortems verilen olaylardan yayınlanmış olay sonrası metinleri.
func (s *Store) PublishedPostmortems(ctx context.Context, ids []int64) (map[int64]string, error) {
	out := map[int64]string{}
	if len(ids) == 0 {
		return out, nil
	}
	q, args := inClause(ids)
	rows, err := s.db.QueryContext(ctx, `SELECT incident_id, body FROM incident_postmortems
		WHERE published = 1 AND body <> '' AND incident_id IN (`+q+`)`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id int64
		var body string
		if err := rows.Scan(&id, &body); err != nil {
			return nil, err
		}
		out[id] = body
	}
	return out, rows.Err()
}
