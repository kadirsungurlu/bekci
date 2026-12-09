package store

import (
	"context"
	"database/sql"
	"errors"
)

// 60: mobil OIDC girişi (503). oidc_states'e mobil dönüş adresi ve istemci
// doğrulayıcı özeti; oidc_mobile_codes callback'in bekci://oidc?code=... ile
// verdiği kısa ömürlü (60 sn), tek kullanımlık kodlar (yalnız SHA-256 özeti).
// Kod DB'de tutulduğu için çok kopyalı panelde de çalışır.
func init() {
	RegisterMigration(60, `
ALTER TABLE oidc_states ADD COLUMN mobile_redirect TEXT NOT NULL DEFAULT '';
ALTER TABLE oidc_states ADD COLUMN challenge TEXT NOT NULL DEFAULT '';
CREATE TABLE oidc_mobile_codes (
	code_hash  TEXT    NOT NULL PRIMARY KEY,
	user_id    INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	challenge  TEXT    NOT NULL,
	expires_at INTEGER NOT NULL
);
`)
}

// CreateOIDCMobileCode kodu (özetiyle) kaydeder; süresi geçmişleri temizler.
func (s *Store) CreateOIDCMobileCode(ctx context.Context, codeHash string, userID int64, challenge string, expiresAt, now int64) error {
	return s.tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM oidc_mobile_codes WHERE expires_at <= ?", now); err != nil {
			return err
		}
		_, err := tx.ExecContext(ctx, "INSERT INTO oidc_mobile_codes (code_hash, user_id, challenge, expires_at) VALUES (?, ?, ?, ?)",
			codeHash, userID, challenge, expiresAt)
		return err
	})
}

// ConsumeOIDCMobileCode kodu okur ve siler (tek kullanımlık; doğrulayıcı
// tutmasa da yanar). Yoksa ya da süresi dolmuşsa ErrNotFound.
func (s *Store) ConsumeOIDCMobileCode(ctx context.Context, codeHash string, now int64) (userID int64, challenge string, err error) {
	err = s.tx(ctx, func(tx *Tx) error {
		var exp int64
		err := tx.QueryRowContext(ctx, "SELECT user_id, challenge, expires_at FROM oidc_mobile_codes WHERE code_hash = ?", codeHash).
			Scan(&userID, &challenge, &exp)
		if errors.Is(err, sql.ErrNoRows) {
			return ErrNotFound
		}
		if err != nil {
			return err
		}
		res, err := tx.ExecContext(ctx, "DELETE FROM oidc_mobile_codes WHERE code_hash = ?", codeHash)
		if err != nil {
			return err
		}
		// Eşzamanlı iki tüketimden yalnız silen kazanır.
		if n, _ := res.RowsAffected(); n == 0 || exp <= now {
			return ErrNotFound
		}
		return nil
	})
	return userID, challenge, err
}
