package store

import (
	"context"
	"database/sql"
	"errors"
)

// Sayfa içeriği değişti (ÜRÜN-26) -------------------------------------------------------
//
// monitor_content her monitörün son görülen içerik özetini tutar (yeniden
// başlatmada değişiklik kaçmasın). Mode seçim kipidir (tüm gövde ya da ifade);
// kip değişince taban sessizce yenilenir.

func init() {
	RegisterMigration(71, `
CREATE TABLE monitor_content (
	monitor_id INTEGER NOT NULL PRIMARY KEY REFERENCES monitors(id) ON DELETE CASCADE,
	hash       TEXT    NOT NULL,
	excerpt    TEXT    NOT NULL DEFAULT '',
	mode       TEXT    NOT NULL DEFAULT '',
	changed_at INTEGER NOT NULL DEFAULT 0,
	updated_at INTEGER NOT NULL
);
`)
	// 26b: önceki özet (ayrıntı kartında eski/yeni karşılaştırma).
	RegisterMigration(72, `ALTER TABLE monitor_content ADD COLUMN prev_excerpt TEXT NOT NULL DEFAULT ''`)
}

// MonitorContent monitörün kayıtlı içerik özeti.
type MonitorContent struct {
	Hash      string
	Excerpt   string
	Mode      string
	ChangedAt int64 // son değişikliğin zamanı (0 = hiç değişmedi)
	// PrevExcerpt son değişiklikten önceki özet (ChangedAt 0 ise boş).
	PrevExcerpt string
	UpdatedAt   int64 // son yazım (okumada dolar)
}

// MonitorContent kayıtlı özeti döner; yoksa nil.
func (s *Store) MonitorContent(ctx context.Context, monitorID int64) (*MonitorContent, error) {
	var c MonitorContent
	err := s.db.QueryRowContext(ctx, "SELECT hash, excerpt, mode, changed_at, prev_excerpt, updated_at FROM monitor_content WHERE monitor_id = ?", monitorID).
		Scan(&c.Hash, &c.Excerpt, &c.Mode, &c.ChangedAt, &c.PrevExcerpt, &c.UpdatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	return &c, nil
}

// SaveMonitorContent özeti yazar (varsa üzerine).
func (s *Store) SaveMonitorContent(ctx context.Context, monitorID int64, c MonitorContent, now int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO monitor_content (monitor_id, hash, excerpt, mode, changed_at, prev_excerpt, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)
		ON CONFLICT (monitor_id) DO UPDATE SET hash = excluded.hash, excerpt = excluded.excerpt, mode = excluded.mode,
			changed_at = excluded.changed_at, prev_excerpt = excluded.prev_excerpt, updated_at = excluded.updated_at`,
		monitorID, c.Hash, c.Excerpt, c.Mode, c.ChangedAt, c.PrevExcerpt, now)
	return err
}
