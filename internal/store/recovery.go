package store

// 100: düzelme onayı (ÜRÜN-113). recovery_retries: çalışmıyor durumundaki
// izleyici kaç ardışık başarılı kontrolden sonra "çalışıyor" sayılır
// (0 = ilk başarılı kontrolde, eski davranış; en çok MaxRecoveryRetries).
// Durum makinesi engine/runner.go process.
func init() {
	RegisterMigration(100, `ALTER TABLE monitors ADD COLUMN recovery_retries INTEGER NOT NULL DEFAULT 0`)
}

// MaxRecoveryRetries düzelme onayı için istenebilecek en çok ek başarılı kontrol.
const MaxRecoveryRetries = 10
