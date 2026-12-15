package store

import (
	"context"
	"strconv"
	"strings"
)

// 65: kişisel iletişim yolları (ÜRÜN-11a, docs/NOBET-TASARIM.md 5).
//
// Kullanıcının kendi sıralı adımları: "hemen iOS push, 5 dk sonra e-posta".
// Ücretsiz sürümde yalnız kayıt olarak durur; Pro nöbet kanalı (oncall)
// o anın nöbetçisini bulunca bu adımları çalıştırır. Kullanıcı silinince
// adımları da gider.
func init() {
	RegisterMigration(65, `
CREATE TABLE user_contacts (
	id        INTEGER PRIMARY KEY,
	user_id   INTEGER NOT NULL REFERENCES users(id) ON DELETE CASCADE,
	ord       INTEGER NOT NULL,
	method    TEXT    NOT NULL,
	target    TEXT    NOT NULL DEFAULT '',
	delay_min INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX user_contacts_user ON user_contacts(user_id, ord);
`)
}

// Contact yöntemleri. Kanal adımı dışa "channel:<id>" olarak görünür;
// tabloda method "channel", target kanal kimliğidir.
const (
	ContactIOS     = "ios"
	ContactWebPush = "webpush"
	ContactEmail   = "email"
	ContactChannel = "channel"

	MaxContactSteps = 5
	MaxContactDelay = 60
)

// UserContact kullanıcının bir iletişim adımı.
type UserContact struct {
	Method   string `json:"method"` // ios | webpush | email | channel:<id>
	DelayMin int    `json:"delay_min"`
}

// ChannelID kanal adımıysa kanal kimliği, değilse 0.
func (c UserContact) ChannelID() int64 {
	v, ok := strings.CutPrefix(c.Method, ContactChannel+":")
	if !ok {
		return 0
	}
	id, err := strconv.ParseInt(v, 10, 64)
	if err != nil || id <= 0 {
		return 0
	}
	return id
}

func splitContactMethod(m string) (method, target string) {
	if id, ok := strings.CutPrefix(m, ContactChannel+":"); ok {
		return ContactChannel, id
	}
	return m, ""
}

// UserContacts kullanıcının adımları, sırasıyla; yoksa boş dilim.
func (s *Store) UserContacts(ctx context.Context, userID int64) ([]UserContact, error) {
	rows, err := s.db.QueryContext(ctx, `SELECT method, target, delay_min FROM user_contacts WHERE user_id = ? ORDER BY ord, id`, userID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []UserContact{}
	for rows.Next() {
		var c UserContact
		var target string
		if err := rows.Scan(&c.Method, &target, &c.DelayMin); err != nil {
			return nil, err
		}
		if c.Method == ContactChannel {
			c.Method += ":" + target
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// SetUserContacts kullanıcının adımlarını tümüyle değiştirir (doğrulama
// çağıranda). Boş liste hepsini siler.
func (s *Store) SetUserContacts(ctx context.Context, userID int64, cs []UserContact) error {
	return s.tx(ctx, func(tx *Tx) error {
		if _, err := tx.ExecContext(ctx, "DELETE FROM user_contacts WHERE user_id = ?", userID); err != nil {
			return err
		}
		for i, c := range cs {
			m, t := splitContactMethod(c.Method)
			if _, err := tx.ExecContext(ctx, `INSERT INTO user_contacts (user_id, ord, method, target, delay_min) VALUES (?, ?, ?, ?, ?)`,
				userID, i, m, t, c.DelayMin); err != nil {
				return err
			}
		}
		return nil
	})
}
