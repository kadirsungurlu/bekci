package store

import (
	"context"
	"database/sql"
	"errors"
)

// 93: kullanıcı davet bağlantısı (ÜRÜN-79). Yönetici e-posta + rol ile davet
// açar; bağlantıdaki belirteç DB'de yalnız SHA-256 özeti olarak durur, tek
// kullanımlık ve süreli. Davetli kendi kullanıcı adını ve şifresini seçer.
func init() {
	RegisterMigration(93, `
CREATE TABLE user_invites (
	id           INTEGER PRIMARY KEY,
	hash         TEXT    NOT NULL UNIQUE,
	email        TEXT    NOT NULL,
	role         TEXT    NOT NULL,
	display_name TEXT    NOT NULL DEFAULT '',
	invited_by   TEXT    NOT NULL DEFAULT '',
	created_at   BIGINT  NOT NULL,
	expires_at   BIGINT  NOT NULL,
	used_at      BIGINT  NOT NULL DEFAULT 0,
	user_id      INTEGER
);
CREATE INDEX user_invites_email ON user_invites (email);
`)
}

// UserInvite bekleyen ya da kullanılmış davet.
type UserInvite struct {
	ID          int64  `json:"id"`
	Email       string `json:"email"`
	Role        string `json:"role"`
	DisplayName string `json:"display_name"`
	InvitedBy   string `json:"invited_by"`
	CreatedAt   int64  `json:"created_at"`
	ExpiresAt   int64  `json:"expires_at"`
	UsedAt      int64  `json:"used_at,omitempty"`
}

// CreateInvite yeni davet; aynı e-postanın kullanılmamış eski davetleri silinir
// (yalnız son bağlantı çalışır), süresi bir haftadan fazla geçmiş
// kullanılmamış kayıtlar da temizlenir.
func (s *Store) CreateInvite(ctx context.Context, tokenHash string, inv *UserInvite) error {
	inv.Email = NormalizeEmail(inv.Email)
	return s.tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, `DELETE FROM user_invites WHERE used_at = 0 AND (email = ? OR expires_at < ?)`,
			inv.Email, inv.CreatedAt-7*86400); err != nil {
			return err
		}
		var err error
		inv.ID, err = insertID(ctx, tx, `INSERT INTO user_invites (hash, email, role, display_name, invited_by, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?)`, tokenHash, inv.Email, inv.Role, inv.DisplayName, inv.InvitedBy, inv.CreatedAt, inv.ExpiresAt)
		return err
	})
}

// PendingInvites süresi dolmamış, kullanılmamış davetler (yeniden eskiye).
func (s *Store) PendingInvites(ctx context.Context, now int64) ([]UserInvite, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT id, email, role, display_name, invited_by, created_at, expires_at
		FROM user_invites WHERE used_at = 0 AND expires_at > ? ORDER BY created_at DESC, id DESC`, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserInvite{}
	for rows.Next() {
		var i UserInvite
		if err := rows.Scan(&i.ID, &i.Email, &i.Role, &i.DisplayName, &i.InvitedBy, &i.CreatedAt, &i.ExpiresAt); err != nil {
			return nil, err
		}
		out = append(out, i)
	}
	return out, rows.Err()
}

// InviteByHash geçerli (süresi dolmamış, kullanılmamış) davet; yoksa ErrNotFound.
func (s *Store) InviteByHash(ctx context.Context, tokenHash string, now int64) (UserInvite, error) {
	var i UserInvite
	err := s.db.QueryRowContext(ctx, `SELECT id, email, role, display_name, invited_by, created_at, expires_at
		FROM user_invites WHERE hash = ? AND used_at = 0 AND expires_at > ?`, tokenHash, now).
		Scan(&i.ID, &i.Email, &i.Role, &i.DisplayName, &i.InvitedBy, &i.CreatedAt, &i.ExpiresAt)
	if errors.Is(err, sql.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// DeleteInvite kullanılmamış daveti geri alır; yoksa ErrNotFound.
func (s *Store) DeleteInvite(ctx context.Context, id int64) (UserInvite, error) {
	var i UserInvite
	err := s.db.QueryRowContext(ctx, `SELECT id, email, role FROM user_invites WHERE id = ? AND used_at = 0`, id).
		Scan(&i.ID, &i.Email, &i.Role)
	if errors.Is(err, sql.ErrNoRows) {
		return i, ErrNotFound
	} else if err != nil {
		return i, err
	}
	_, err = s.db.ExecContext(ctx, `DELETE FROM user_invites WHERE id = ? AND used_at = 0`, id)
	return i, err
}

// AcceptInvite daveti tek kullanımlık harcar ve kullanıcıyı açar (şifreyi
// davetli seçtiği için zorunlu değişim yok, tüm izleyicileri görür). Davet
// eşzamanlı ikinci istekte harcanmışsa ErrNotFound.
func (s *Store) AcceptInvite(ctx context.Context, tokenHash string, u *User, hash string, now int64) error {
	return s.tx(ctx, func(tx *Tx) error {
		res, err := tx.ExecContext(ctx, `UPDATE user_invites SET used_at = ? WHERE hash = ? AND used_at = 0 AND expires_at > ?`, now, tokenHash, now)
		if err != nil {
			return err
		}
		if n, _ := res.RowsAffected(); n == 0 {
			return ErrNotFound
		}
		u.CreatedAt = now
		u.AllMonitors = true
		u.ID, err = insertID(ctx, tx, `
			INSERT INTO users (username, display_name, role, disabled, must_change_password,
				all_monitors, password_hash, created_at, email)
			VALUES (?, ?, ?, 0, 0, 1, ?, ?, ?)`,
			u.Username, u.DisplayName, u.Role, hash, now, NormalizeEmail(u.Email))
		if IsUniqueViolation(err) && u.Email != "" {
			if taken, _ := s.emailTakenTx(ctx, tx, u.Email, 0); taken {
				return ErrEmailTaken
			}
		}
		if err != nil {
			return err
		}
		_, err = tx.ExecContext(ctx, `UPDATE user_invites SET user_id = ? WHERE hash = ?`, u.ID, tokenHash)
		return err
	})
}
