package store

// SAĞLAM-SERTYANLIS1: ajanın bildirdiği bilgi sertifikası nedeni
// (metrics.CertSelfSigned / CertLocalCA / CertUnusedVolume). Boş = olağan.
func init() {
	RegisterMigration(123, `ALTER TABLE inv_certs ADD COLUMN note TEXT NOT NULL DEFAULT '';`)
}
