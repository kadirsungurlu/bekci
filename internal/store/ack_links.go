package store

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"errors"
)

// 86: bildirim e-postasındaki imzalı onay/ertele bağlantısı (ÜRÜN-67).
// Belirteç yalnız e-postada düz durur; DB'de SHA-256 özeti. Tek kullanımlık
// (onay ya da erteleme ilk tıklamada tüketilir) ve süreli.
func init() {
	RegisterMigration(86, `
CREATE TABLE incident_ack_links (
	hash        TEXT PRIMARY KEY,
	incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	channel     TEXT NOT NULL DEFAULT '',
	created_at  BIGINT NOT NULL,
	expires_at  BIGINT NOT NULL,
	used_at     BIGINT NOT NULL DEFAULT 0,
	used_action TEXT NOT NULL DEFAULT ''
);
CREATE INDEX incident_ack_links_exp ON incident_ack_links (expires_at);
`)
	// 90: bağlantıyı taşıyan kanal türü (ÜRÜN-37a: email | slack); işlem kaydı
	// ve acked_by kaynağı buna göre yazılır.
	RegisterMigration(90, `ALTER TABLE incident_ack_links ADD COLUMN via TEXT NOT NULL DEFAULT 'email'`)
}

// AckLink e-posta onay bağlantısı kaydı.
type AckLink struct {
	IncidentID int64
	Channel    string // bağlantıyı taşıyan kanalın adı (işlem kaydı için)
	Via        string // kanal türü: email | slack
	ExpiresAt  int64
	UsedAt     int64
	UsedAction string // ack | snooze
}

func ackLinkHash(token string) string {
	sum := sha256.Sum256([]byte(token))
	return hex.EncodeToString(sum[:])
}

// CreateAckLink olay için yeni belirteç üretir; düz belirteci döner. Süresi bir
// haftadan fazla geçmiş kayıtlar bu sırada silinir.
func (s *Store) CreateAckLink(ctx context.Context, incidentID int64, channel string, now, expires int64) (string, error) {
	return s.CreateAckLinkVia(ctx, incidentID, "email", channel, now, expires)
}

// CreateAckLinkVia CreateAckLink'in kanal türünü (email | slack) de saklayan biçimi.
func (s *Store) CreateAckLinkVia(ctx context.Context, incidentID int64, via, channel string, now, expires int64) (string, error) {
	b := make([]byte, 24)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := base64.RawURLEncoding.EncodeToString(b)
	s.db.ExecContext(ctx, `DELETE FROM incident_ack_links WHERE expires_at < ?`, now-7*86400)
	_, err := s.db.ExecContext(ctx, `INSERT INTO incident_ack_links (hash, incident_id, channel, via, created_at, expires_at)
		VALUES (?, ?, ?, ?, ?, ?)`, ackLinkHash(token), incidentID, channel, via, now, expires)
	if err != nil {
		return "", err
	}
	return token, nil
}

// GetAckLink belirtecin kaydı; yoksa ErrNotFound.
func (s *Store) GetAckLink(ctx context.Context, token string) (AckLink, error) {
	var l AckLink
	err := s.db.QueryRowContext(ctx, `SELECT incident_id, channel, via, expires_at, used_at, used_action
		FROM incident_ack_links WHERE hash = ?`, ackLinkHash(token)).
		Scan(&l.IncidentID, &l.Channel, &l.Via, &l.ExpiresAt, &l.UsedAt, &l.UsedAction)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	return l, err
}

// UseAckLink belirteci tüketir; kullanılmış ya da süresi geçmişse false.
func (s *Store) UseAckLink(ctx context.Context, token, action string, now int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `UPDATE incident_ack_links SET used_at = ?, used_action = ?
		WHERE hash = ? AND used_at = 0 AND expires_at > ?`, now, action, ackLinkHash(token), now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}
