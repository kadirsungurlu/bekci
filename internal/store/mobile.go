package store

import (
	"context"
	"database/sql"
	"errors"
)

// 57: mobil cihazlar (iOS uygulaması). Cihaz belirteci api_keys satırıdır
// (scope "mobile", önek "ubm_"); bu tablo cihaza özgü üst bilgiyi tutar.
// Belirteç iptal edilince push_token da silinir. push_* alanları bildirim
// kanalı türü için ayrılmıştır (506); şimdilik yalnız kayıt/silme uçları yazar.
func init() {
	RegisterMigration(57, `
CREATE TABLE mobile_devices (
	id          INTEGER PRIMARY KEY,
	user_id     INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	key_id      INTEGER NOT NULL UNIQUE REFERENCES api_keys(id) ON DELETE CASCADE,
	name        TEXT    NOT NULL,
	platform    TEXT    NOT NULL,
	app_version TEXT    NOT NULL DEFAULT '',
	locale      TEXT    NOT NULL DEFAULT '',
	push_token  TEXT    NOT NULL DEFAULT '',
	push_env    TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL
);
CREATE INDEX mobile_devices_user ON mobile_devices(user_id);
`)
}

// 58: cihaz erişim düzeyi ve onay anahtarı (MOBIL-TASARIM-2 4.1, 4.4).
// manage = 1: yönetim düzeyi (AppSettings.MobileManage açıksa etkin). Var olan
// cihazlar 0'da kalır (müdahale; rolü viewer olan belirteç yalnız izler).
// confirm_key: Secure Enclave açık anahtarı (SPKI base64); doğrulama api/mobile_confirm.go.
func init() {
	RegisterMigration(58, `
ALTER TABLE mobile_devices ADD COLUMN manage INTEGER NOT NULL DEFAULT 0;
ALTER TABLE mobile_devices ADD COLUMN confirm_key TEXT NOT NULL DEFAULT '';
ALTER TABLE mobile_devices ADD COLUMN confirm_key_at INTEGER NOT NULL DEFAULT 0;
`)
}

// ScopeMobile cihaz belirteci kapsamı: okuma izin listesi + yalnız mobil
// uygulamanın ihtiyacı olan yazmalar (api/mobile_scope.go).
const ScopeMobile = "mobile"

// MobileDevice bir kullanıcının mobil cihazı (geçerli belirteciyle birlikte).
type MobileDevice struct {
	ID            int64  `json:"id"`
	UserID        int64  `json:"user_id"`
	Username      string `json:"username"`
	KeyID         int64  `json:"-"`
	Name          string `json:"name"`
	Platform      string `json:"platform"`
	AppVersion    string `json:"app_version"`
	Locale        string `json:"locale"`
	Role          string `json:"role"`           // belirtecin rolü; viewer = yalnız izleme
	PushEnv       string `json:"push_env"`       // sandbox | production | ""
	PushToken     string `json:"-"`              // APNs belirteci (yanıtta yok)
	Push          bool   `json:"push"`           // push belirteci kayıtlı mı
	Manage        bool   `json:"manage"`         // yönetim izni (cihazda kayıtlı; panel anahtarı ayrı)
	ConfirmKey    string `json:"-"`              // onay açık anahtarı (SPKI base64)
	ConfirmKeyAt  int64  `json:"confirm_key_at"` // anahtarın kaydedildiği an; 0 = yok
	ActivityToken string `json:"-"`              // Canlı Etkinlik başlatma belirteci (iOS 17.2+, 545)
	CreatedAt     int64  `json:"created_at"`
	LastUsedAt    int64  `json:"last_used_at"`
	ExpiresAt     int64  `json:"expires_at"`
	RevokedAt     int64  `json:"revoked_at"`
}

const mobileCols = `d.id, d.user_id, u.username, d.key_id, d.name, d.platform, d.app_version, d.locale,
	k.role, d.push_env, d.push_token, d.manage, d.confirm_key, d.confirm_key_at, d.activity_token, d.created_at, k.last_used_at, k.expires_at, k.revoked_at`

func scanMobile(sc scanner) (MobileDevice, error) {
	var d MobileDevice
	var used, exp, rev sql.NullInt64
	var manage int
	err := sc.Scan(&d.ID, &d.UserID, &d.Username, &d.KeyID, &d.Name, &d.Platform, &d.AppVersion, &d.Locale,
		&d.Role, &d.PushEnv, &d.PushToken, &manage, &d.ConfirmKey, &d.ConfirmKeyAt, &d.ActivityToken, &d.CreatedAt, &used, &exp, &rev)
	d.Manage = manage != 0
	d.LastUsedAt, d.ExpiresAt, d.RevokedAt = used.Int64, exp.Int64, rev.Int64
	d.Push = d.PushToken != ""
	return d, err
}

const mobileFrom = ` FROM mobile_devices d JOIN api_keys k ON k.id = d.key_id JOIN users u ON u.id = d.user_id`

// CreateMobileDevice belirteç (api_keys) ve cihaz satırını birlikte yazar;
// d.KeyID ve d.ID dolar.
func (s *Store) CreateMobileDevice(ctx context.Context, k *APIKey, d *MobileDevice) error {
	return s.tx(ctx, func(tx *Tx) error {
		if err := tx.QueryRowContext(ctx, `
			INSERT INTO api_keys (user_id, name, prefix, key_hash, role, scope, created_at, expires_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			k.UserID, k.Name, k.Prefix, k.Hash, k.Role, k.Scope, k.CreatedAt, nullInt(k.ExpiresAt)).Scan(&k.ID); err != nil {
			return err
		}
		d.KeyID, d.UserID = k.ID, k.UserID
		return tx.QueryRowContext(ctx, `
			INSERT INTO mobile_devices (user_id, key_id, name, platform, app_version, locale, manage, confirm_key, confirm_key_at, created_at)
			VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?) RETURNING id`,
			d.UserID, d.KeyID, d.Name, d.Platform, d.AppVersion, d.Locale, boolInt(d.Manage), d.ConfirmKey, d.ConfirmKeyAt,
			d.CreatedAt).Scan(&d.ID)
	})
}

func (s *Store) GetMobileDevice(ctx context.Context, id int64) (MobileDevice, error) {
	d, err := scanMobile(s.db.QueryRowContext(ctx, "SELECT "+mobileCols+mobileFrom+" WHERE d.id = ?", id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// MobileDeviceByKey belirtecin cihazı.
func (s *Store) MobileDeviceByKey(ctx context.Context, keyID int64) (MobileDevice, error) {
	d, err := scanMobile(s.db.QueryRowContext(ctx, "SELECT "+mobileCols+mobileFrom+" WHERE d.key_id = ?", keyID))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// ListMobileDevices iptal edilmemiş cihazlar; userID 0 ise herkesinki. En yeni önce.
func (s *Store) ListMobileDevices(ctx context.Context, userID int64) ([]MobileDevice, error) {
	q := "SELECT " + mobileCols + mobileFrom + " WHERE k.revoked_at IS NULL"
	var args []any
	if userID != 0 {
		q += " AND d.user_id = ?"
		args = append(args, userID)
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY d.id DESC", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []MobileDevice{}
	for rows.Next() {
		d, err := scanMobile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// RevokeMobileDevice belirteci iptal eder ve push belirtecini siler.
func (s *Store) RevokeMobileDevice(ctx context.Context, d MobileDevice, now int64) error {
	if err := s.RevokeAPIKey(ctx, d.KeyID, now); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "UPDATE mobile_devices SET push_token = '', push_env = '', activity_token = '' WHERE id = ?", d.ID)
	return err
}

// SetMobilePush push belirtecini kaydeder; token boşsa siler.
func (s *Store) SetMobilePush(ctx context.Context, id int64, token, env, locale string) error {
	_, err := s.db.ExecContext(ctx, `
		UPDATE mobile_devices SET push_token = ?, push_env = ?, locale = CASE WHEN ? = '' THEN locale ELSE ? END
		WHERE id = ?`, token, env, locale, locale, id)
	return err
}

// CountMobileDevices kullanıcının geçerli cihaz sayısı.
func (s *Store) CountMobileDevices(ctx context.Context, userID int64) (int, error) {
	var n int
	err := s.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM mobile_devices d JOIN api_keys k ON k.id = d.key_id
		WHERE d.user_id = ? AND k.revoked_at IS NULL`, userID).Scan(&n)
	return n, err
}

// RevokeUserMobileDevices kullanıcının tüm cihazlarını iptal eder (şifre değişimi).
func (s *Store) RevokeUserMobileDevices(ctx context.Context, userID, now int64) error {
	if _, err := s.db.ExecContext(ctx, `
		UPDATE mobile_devices SET push_token = '', push_env = '', activity_token = '' WHERE user_id = ?`, userID); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `
		UPDATE api_keys SET revoked_at = ? WHERE user_id = ? AND scope = ? AND revoked_at IS NULL`,
		now, userID, ScopeMobile)
	return err
}

// SetMobileManage cihazın yönetim iznini açar/kapatır. Açarken belirtecin rolü
// sahibinin güncel rolüne çekilir (yalnız izle cihazı da yönetebilsin); kapatma
// rolü değiştirmez.
func (s *Store) SetMobileManage(ctx context.Context, d MobileDevice, on bool, ownerRole string) error {
	return s.tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, "UPDATE mobile_devices SET manage = ? WHERE id = ?", boolInt(on), d.ID); err != nil {
			return err
		}
		if !on || ownerRole == "" {
			return nil
		}
		_, err := tx.ExecContext(ctx, "UPDATE api_keys SET role = ? WHERE id = ?", ownerRole, d.KeyID)
		return err
	})
}

// SetMobileConfirmKey cihazın onay açık anahtarını kaydeder (SPKI base64).
func (s *Store) SetMobileConfirmKey(ctx context.Context, id int64, key string, now int64) error {
	_, err := s.db.ExecContext(ctx, "UPDATE mobile_devices SET confirm_key = ?, confirm_key_at = ? WHERE id = ?", key, now, id)
	return err
}

// MobileManageByKey belirtecin cihazında yönetim izni kayıtlı mı (kapsam denetimi).
func (s *Store) MobileManageByKey(ctx context.Context, keyID int64) (bool, error) {
	var m int
	err := s.db.QueryRowContext(ctx, "SELECT manage FROM mobile_devices WHERE key_id = ?", keyID).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return false, nil
	}
	return m != 0, err
}

// MobilePushTargets push belirteci kayıtlı, belirteci geçerli (iptal edilmemiş,
// süresi dolmamış) cihazlar; usernames boşsa herkesinki. Yalnız etkin kullanıcılar.
func (s *Store) MobilePushTargets(ctx context.Context, usernames []string, now int64) ([]MobileDevice, error) {
	q := "SELECT " + mobileCols + mobileFrom + ` WHERE k.revoked_at IS NULL AND d.push_token <> ''
		AND (k.expires_at IS NULL OR k.expires_at = 0 OR k.expires_at > ?) AND u.disabled = 0`
	args := []any{now}
	if len(usernames) > 0 {
		q += " AND LOWER(u.username) IN (" + placeholders(len(usernames)) + ")"
		for _, u := range usernames {
			args = append(args, u)
		}
	}
	rows, err := s.db.QueryContext(ctx, q+" ORDER BY d.user_id, d.id", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MobileDevice
	for rows.Next() {
		d, err := scanMobile(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// ClearMobilePushToken APNs'nin geçersiz saydığı belirteci siler (aynı belirteç
// birden çok satırda olabilir: yeniden giriş).
func (s *Store) ClearMobilePushToken(ctx context.Context, token string) error {
	_, err := s.db.ExecContext(ctx, "UPDATE mobile_devices SET push_token = '', push_env = '' WHERE push_token = ?", token)
	return err
}
