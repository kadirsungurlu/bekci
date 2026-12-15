package store

// 68: durum sayfasında yanıt süresi grafiği (ÜRÜN-20). Veri api/public_latency.go.
func init() {
	RegisterMigration(68, `ALTER TABLE status_pages ADD COLUMN show_latency INTEGER NOT NULL DEFAULT 0`)
}
