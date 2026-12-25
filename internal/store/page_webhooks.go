package store

import (
	"context"
)

// 73: durum sayfası webhook / Slack aboneleri (ÜRÜN-27). E-posta abonelerinden
// ayrı: ziyaretçi değil sayfayı düzenleyen ekler (adres sunucunun kendisinden
// çağrılır; GUV-O4a gereği editör iç ağ adresi giremez). kind webhook ise
// gövde JSON, X-Bekci-Signature başlığı secret ile HMAC-SHA256; slack ise
// Slack gelen webhook {"text": ...}. Sayfa silinince gider; yedeğe sayfayla girer (SAĞLAM-DEP6b).
func init() {
	RegisterMigration(73, `
CREATE TABLE page_webhooks (
	id          INTEGER PRIMARY KEY,
	page_id     INTEGER NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
	kind        TEXT    NOT NULL,
	url         TEXT    NOT NULL,
	secret      TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	last_at     INTEGER NOT NULL DEFAULT 0,
	last_error  TEXT    NOT NULL DEFAULT ''
);
CREATE INDEX page_webhooks_page ON page_webhooks(page_id);
`)
}

// MaxPageWebhooks bir sayfadaki en fazla webhook abonesi.
const MaxPageWebhooks = 20

// PageWebhook durum sayfası webhook abonesi.
type PageWebhook struct {
	ID        int64  `json:"id"`
	PageID    int64  `json:"page_id"`
	Kind      string `json:"kind"` // webhook | slack
	URL       string `json:"url"`
	Secret    string `json:"-"`
	CreatedAt int64  `json:"created_at"`
	LastAt    int64  `json:"last_at"`
	LastError string `json:"last_error"`
}

const pwCols = `id, page_id, kind, url, secret, created_at, last_at, last_error`

// ListPageWebhooks sayfanın webhook aboneleri.
func (s *Store) ListPageWebhooks(ctx context.Context, pageID int64) ([]PageWebhook, error) {
	rows, err := s.db.QueryContext(ctx, "SELECT "+pwCols+" FROM page_webhooks WHERE page_id = ? ORDER BY id", pageID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []PageWebhook{}
	for rows.Next() {
		var w PageWebhook
		if err := rows.Scan(&w.ID, &w.PageID, &w.Kind, &w.URL, &w.Secret, &w.CreatedAt, &w.LastAt, &w.LastError); err != nil {
			return nil, err
		}
		out = append(out, w)
	}
	return out, rows.Err()
}

// CountPageWebhooks sayfadaki webhook abonesi sayısı.
func (s *Store) CountPageWebhooks(ctx context.Context, pageID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM page_webhooks WHERE page_id = ?", pageID).Scan(&n)
	return n, err
}

// CreatePageWebhook yeni abone ekler.
func (s *Store) CreatePageWebhook(ctx context.Context, w *PageWebhook) error {
	return s.db.QueryRowContext(ctx, `INSERT INTO page_webhooks (page_id, kind, url, secret, created_at)
		VALUES (?, ?, ?, ?, ?) RETURNING id`, w.PageID, w.Kind, w.URL, w.Secret, w.CreatedAt).Scan(&w.ID)
}

// DeletePageWebhook sayfanın abonesini siler.
func (s *Store) DeletePageWebhook(ctx context.Context, pageID, id int64) error {
	res, err := s.db.ExecContext(ctx, "DELETE FROM page_webhooks WHERE id = ? AND page_id = ?", id, pageID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

// SetPageWebhookResult son gönderim sonucunu yazar (errText boş: başarılı).
func (s *Store) SetPageWebhookResult(ctx context.Context, id, at int64, errText string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE page_webhooks SET last_at = ?, last_error = ? WHERE id = ?", at, errText, id)
	return err
}
