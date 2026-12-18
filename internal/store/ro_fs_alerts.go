package store

// ÜRÜN-134: salt okunur dosya sistemi kuralı. Var olan sunuculara pasif
// eklenir (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (1 bölüm, 1 dk).
func init() {
	RegisterMigration(113, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'ro_fs', 1, 1, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'ro_fs');
`)
}
