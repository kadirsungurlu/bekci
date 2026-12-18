package store

import (
	"context"
	"time"
)

// TLS sertifikası beklenmeden değişti (ÜRÜN-133) -----------------------------
//
// monitor_cert_seen monitörün son görülen sertifikalarını (en çok CertSeenMax)
// tutar. CDN kenarları farklı sertifika sunabildiği için yalnız daha önce hiç
// görülmemiş parmak izi "değişiklik" sayılır.

// CertSeenMax monitör başına saklanan sertifika sayısı.
const CertSeenMax = 5

func init() {
	RegisterMigration(111, `
CREATE TABLE monitor_cert_seen (
	monitor_id INTEGER NOT NULL REFERENCES monitors(id) ON DELETE CASCADE,
	fp         TEXT    NOT NULL,
	issuer     TEXT    NOT NULL DEFAULT '',
	not_after  INTEGER NOT NULL DEFAULT 0,
	seen_at    INTEGER NOT NULL,
	PRIMARY KEY (monitor_id, fp)
);
`)
}

// CertSeen görülen bir sertifika.
type CertSeen struct {
	FP       string // SHA-256 (hex)
	Issuer   string
	NotAfter int64
	SeenAt   int64 // ilk görülme
}

// CertSeenList monitörün kayıtlı sertifikaları, en yeni ilk görülen önce.
func (s *Store) CertSeenList(ctx context.Context, monitorID int64) ([]CertSeen, error) {
	rows, err := s.db.QueryContext(ctx,
		"SELECT fp, issuer, not_after, seen_at FROM monitor_cert_seen WHERE monitor_id = ? ORDER BY seen_at DESC, fp",
		monitorID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []CertSeen
	for rows.Next() {
		var c CertSeen
		if err := rows.Scan(&c.FP, &c.Issuer, &c.NotAfter, &c.SeenAt); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// AddCertSeen yeni sertifikayı kaydeder ve en eskileri CertSeenMax'a budar.
func (s *Store) AddCertSeen(ctx context.Context, monitorID int64, c CertSeen) error {
	if c.SeenAt == 0 {
		c.SeenAt = time.Now().Unix()
	}
	if _, err := s.db.ExecContext(ctx,
		"INSERT INTO monitor_cert_seen (monitor_id, fp, issuer, not_after, seen_at) VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING",
		monitorID, c.FP, c.Issuer, c.NotAfter, c.SeenAt); err != nil {
		return err
	}
	_, err := s.db.ExecContext(ctx, `DELETE FROM monitor_cert_seen WHERE monitor_id = ? AND fp NOT IN (
	SELECT fp FROM monitor_cert_seen WHERE monitor_id = ? ORDER BY seen_at DESC, fp LIMIT ?)`,
		monitorID, monitorID, CertSeenMax)
	return err
}
