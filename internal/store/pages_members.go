package store

// 88: durum sayfası erişimi "yalnız panel kullanıcıları" (ÜRÜN-69). Açıkken
// sayfayı yalnız oturumu olan panel kullanıcıları görür; şifre de konmuşsa
// şifreyi bilen ziyaretçi de açabilir (ikisinden biri yeter).
func init() {
	RegisterMigration(88, `ALTER TABLE status_pages ADD COLUMN members_only INTEGER NOT NULL DEFAULT 0`)
	// 92: arama motorlarından gizle (ÜRÜN-80): X-Robots-Tag + meta robots.
	RegisterMigration(92, `ALTER TABLE status_pages ADD COLUMN noindex INTEGER NOT NULL DEFAULT 0`)
}

// Private sayfa herkese açık değil (şifreli ya da yalnız panel kullanıcıları):
// gömme bileşen, rozet, takvim, Statuspage JSON ve RSS bağlantısı kapalıdır.
func (p StatusPage) Private() bool { return p.HasPassword || p.MembersOnly }
