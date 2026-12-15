package store

// 63: durum sayfası özel CSS (ÜRÜN-8). Boyut ve içerik denetimi api/pages_css.go.
func init() {
	RegisterMigration(63, `ALTER TABLE status_pages ADD COLUMN custom_css TEXT NOT NULL DEFAULT ''`)
}
