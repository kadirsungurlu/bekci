package store

import (
	"context"
	"database/sql"
	"errors"
)

// 70: Telegram hesabı -> Bekci kullanıcısı eşlemesi (ÜRÜN-24). Telegram
// bildirimindeki Onayla / 1 sa ertele düğmesine basan kişi, bu eşlemeyle
// panel kullanıcısı olarak işlem yapar; eşlemesi olmayanın tıklaması reddedilir.
// Kullanıcı başına bir Telegram hesabı; kullanıcı silinince eşleme de gider.
func init() {
	RegisterMigration(70, `
CREATE TABLE telegram_links (
	tg_user_id  INTEGER NOT NULL PRIMARY KEY,
	user_id     INTEGER NOT NULL UNIQUE REFERENCES users(id) ON DELETE CASCADE,
	tg_username TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL
);
`)
}

// TelegramLink kullanıcının bağlı Telegram hesabı.
type TelegramLink struct {
	TgUserID   int64  `json:"tg_user_id"`
	TgUsername string `json:"tg_username"`
	CreatedAt  int64  `json:"created_at"`
}

// SetTelegramLink kullanıcıyı Telegram hesabına bağlar; kullanıcının ya da
// Telegram hesabının önceki eşlemesi kaldırılır.
func (s *Store) SetTelegramLink(ctx context.Context, userID, tgUserID int64, tgUsername string, now int64) error {
	return s.tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM telegram_links WHERE user_id = ? OR tg_user_id = ?", userID, tgUserID); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO telegram_links (tg_user_id, user_id, tg_username, created_at) VALUES (?, ?, ?, ?)",
			tgUserID, userID, tgUsername, now)
		return err
	})
}

// TelegramLinkOf kullanıcının eşlemesi; yoksa ok false.
func (s *Store) TelegramLinkOf(ctx context.Context, userID int64) (TelegramLink, bool, error) {
	var l TelegramLink
	err := s.db.QueryRowContext(ctx, "SELECT tg_user_id, tg_username, created_at FROM telegram_links WHERE user_id = ?", userID).
		Scan(&l.TgUserID, &l.TgUsername, &l.CreatedAt)
	if errors.Is(err, sql.ErrNoRows) {
		return l, false, nil
	}
	return l, err == nil, err
}

// TelegramUser Telegram hesabına bağlı Bekci kullanıcısının kimliği; yoksa 0.
func (s *Store) TelegramUser(ctx context.Context, tgUserID int64) (int64, error) {
	var id int64
	err := s.db.QueryRowContext(ctx, "SELECT user_id FROM telegram_links WHERE tg_user_id = ?", tgUserID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return 0, nil
	}
	return id, err
}

// DeleteTelegramLink kullanıcının eşlemesini kaldırır.
func (s *Store) DeleteTelegramLink(ctx context.Context, userID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM telegram_links WHERE user_id = ?", userID)
	return err
}
