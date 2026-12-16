package store

import "context"

// 87: abonelere bakım hatırlatması (ÜRÜN-68). status_pages.maint_remind_hours
// başlamadan kaç saat önce hatırlatılacağı (0 = hatırlatma yok; başladı/bitti
// iletisi yine gider). maint_notices her tekrar + ileti türü + sayfa için tek
// gönderimi garanti eder (yeniden başlatmada tekrar gitmez).
func init() {
	RegisterMigration(87, `
ALTER TABLE status_pages ADD COLUMN maint_remind_hours INTEGER NOT NULL DEFAULT 24;
CREATE TABLE maint_notices (
	maintenance_id INTEGER NOT NULL REFERENCES maintenance(id) ON DELETE CASCADE,
	occ_start      BIGINT NOT NULL,
	kind           TEXT NOT NULL,
	page_id        INTEGER NOT NULL REFERENCES status_pages(id) ON DELETE CASCADE,
	sent_at        BIGINT NOT NULL,
	PRIMARY KEY (maintenance_id, occ_start, kind, page_id)
);
CREATE INDEX maint_notices_sent ON maint_notices (sent_at);
`)
}

// MaxMaintRemindHours sayfa ayarının üst sınırı (7 gün).
const MaxMaintRemindHours = 168

// ClaimMaintNotice iletiyi gönderilmiş say; daha önce alınmışsa false döner.
func (s *Store) ClaimMaintNotice(ctx context.Context, maintID, occStart int64, kind string, pageID, now int64) (bool, error) {
	res, err := s.db.ExecContext(ctx, `INSERT INTO maint_notices (maintenance_id, occ_start, kind, page_id, sent_at)
		VALUES (?, ?, ?, ?, ?) ON CONFLICT DO NOTHING`, maintID, occStart, kind, pageID, now)
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n == 1, err
}

// PruneMaintNotices eski kayıtları siler.
func (s *Store) PruneMaintNotices(ctx context.Context, before int64) error {
	_, err := s.db.ExecContext(ctx, `DELETE FROM maint_notices WHERE sent_at < ?`, before)
	return err
}

func maintRemindOr(h int) int {
	if h < 0 {
		return 0
	}
	return min(h, MaxMaintRemindHours)
}
