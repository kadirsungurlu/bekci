package store

// 85: izleyici runbook bağlantısı (ÜRÜN-58). Açıklama (description) ile
// birlikte kesinti bildiriminin gövdesine yazılır.
func init() {
	RegisterMigration(85, `ALTER TABLE monitors ADD COLUMN runbook_url TEXT NOT NULL DEFAULT ''`)
}
