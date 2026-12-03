package store

import "context"

// 59: iOS Canlı Etkinlik (545). mobile_devices.activity_token cihazın
// "başlatma" belirteci (push-to-start, iOS 17.2+): yeni olayda panel etkinliği
// uzaktan açar. mobile_activities her açık etkinliğin güncelleme belirteci;
// olay onaylanınca/susturulunca güncellenir, kapanınca bitirilip silinir.
func init() {
	RegisterMigration(59, `
ALTER TABLE mobile_devices ADD COLUMN activity_token TEXT NOT NULL DEFAULT '';
CREATE TABLE mobile_activities (
	id          INTEGER PRIMARY KEY,
	device_id   INTEGER NOT NULL REFERENCES mobile_devices(id) ON DELETE CASCADE,
	incident_id INTEGER NOT NULL REFERENCES incidents(id) ON DELETE CASCADE,
	token       TEXT    NOT NULL,
	env         TEXT    NOT NULL DEFAULT '',
	created_at  INTEGER NOT NULL,
	UNIQUE (device_id, incident_id)
);
CREATE INDEX mobile_activities_incident ON mobile_activities(incident_id);
`)
}

// MobileActivity bir olayın bir cihazdaki Canlı Etkinliği (güncelleme belirteciyle).
type MobileActivity struct {
	DeviceID   int64
	UserID     int64
	IncidentID int64
	Token      string
	Env        string // sandbox | production
	Locale     string
}

// SetMobileActivityStart başlatma belirtecini kaydeder; boşsa siler. env
// doluysa ve cihazın bildirim belirteci yoksa push_env de yazılır (ikisi aynı derlemenin ortamı).
func (s *Store) SetMobileActivityStart(ctx context.Context, deviceID int64, token, env string) error {
	_, err := s.db.ExecContext(ctx, `UPDATE mobile_devices SET activity_token = ?,
		push_env = CASE WHEN ? <> '' AND push_token = '' THEN ? ELSE push_env END WHERE id = ?`, token, env, env, deviceID)
	return err
}

// UpsertMobileActivity olayın bu cihazdaki etkinlik belirtecini yazar (yenisi eskisinin yerine).
func (s *Store) UpsertMobileActivity(ctx context.Context, deviceID, incidentID int64, token, env string, now int64) error {
	_, err := s.db.ExecContext(ctx, `
		INSERT INTO mobile_activities (device_id, incident_id, token, env, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (device_id, incident_id) DO UPDATE SET token = excluded.token, env = excluded.env, created_at = excluded.created_at`,
		deviceID, incidentID, token, env, now)
	return err
}

// DeleteMobileActivity cihazın bir olaydaki (incidentID 0 ise tüm) etkinlik kayıtlarını siler.
func (s *Store) DeleteMobileActivity(ctx context.Context, deviceID, incidentID int64) error {
	if incidentID == 0 {
		_, err := s.db.ExecContext(ctx, "DELETE FROM mobile_activities WHERE device_id = ?", deviceID)
		return err
	}
	_, err := s.db.ExecContext(ctx, "DELETE FROM mobile_activities WHERE device_id = ? AND incident_id = ?", deviceID, incidentID)
	return err
}

// DeleteIncidentActivities olayın tüm etkinlik kayıtlarını siler (olay kapandı).
func (s *Store) DeleteIncidentActivities(ctx context.Context, incidentID int64) error {
	_, err := s.db.ExecContext(ctx, "DELETE FROM mobile_activities WHERE incident_id = ?", incidentID)
	return err
}

// ClearMobileActivityToken APNs'nin geçersiz saydığı etkinlik belirtecini
// (güncelleme ya da başlatma) siler.
func (s *Store) ClearMobileActivityToken(ctx context.Context, token string) error {
	if _, err := s.db.ExecContext(ctx, "DELETE FROM mobile_activities WHERE token = ?", token); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, "UPDATE mobile_devices SET activity_token = '' WHERE activity_token = ?", token)
	return err
}

// IncidentActivities olayın geçerli cihazlardaki (iptal edilmemiş, süresi
// dolmamış belirteç, etkin kullanıcı) etkinlikleri.
func (s *Store) IncidentActivities(ctx context.Context, incidentID, now int64) ([]MobileActivity, error) {
	rows, err := s.db.QueryContext(ctx, `
		SELECT a.device_id, d.user_id, a.incident_id, a.token, a.env, d.locale
		FROM mobile_activities a JOIN mobile_devices d ON d.id = a.device_id
		JOIN api_keys k ON k.id = d.key_id JOIN users u ON u.id = d.user_id
		WHERE a.incident_id = ? AND k.revoked_at IS NULL AND u.disabled = 0
		AND (k.expires_at IS NULL OR k.expires_at = 0 OR k.expires_at > ?)
		ORDER BY a.device_id`, incidentID, now)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []MobileActivity
	for rows.Next() {
		var a MobileActivity
		if err := rows.Scan(&a.DeviceID, &a.UserID, &a.IncidentID, &a.Token, &a.Env, &a.Locale); err != nil {
			return nil, err
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

// HasMobileActivity cihazda bu olay için etkinlik kayıtlı mı (yeniden başlatmayı önler).
func (s *Store) HasMobileActivity(ctx context.Context, deviceID, incidentID int64) bool {
	var n int
	err := s.db.QueryRowContext(ctx, "SELECT COUNT(*) FROM mobile_activities WHERE device_id = ? AND incident_id = ?",
		deviceID, incidentID).Scan(&n)
	return err == nil && n > 0
}
