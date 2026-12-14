package store

// 62: monitör bağımlılığı. depends_on üst monitör; üst monitör silinirse bağ
// düşer (alt monitör kalır). Bildirim bastırma engine/depends.go'da.
func init() {
	RegisterMigration(62, `
ALTER TABLE monitors ADD COLUMN depends_on BIGINT REFERENCES monitors(id) ON DELETE SET NULL;
CREATE INDEX monitors_depends_on ON monitors(depends_on);
`)
}

// EventDependency işlem geçmişi: üst monitör çalışmadığı için bildirim
// bastırıldı / bekletildi / sonradan gönderildi (data: parent_id, parent, state).
const EventDependency = "dependency"
