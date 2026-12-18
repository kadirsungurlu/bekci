package store

// ÜRÜN-132: SMART disk sağlığı kuralı. Var olan sunuculara pasif eklenir
// (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (1 disk, 5 dk).
func init() {
	RegisterMigration(112, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'smart', 1, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'smart');
`)
}
