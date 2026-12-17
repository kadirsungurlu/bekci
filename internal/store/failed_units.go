package store

// ÜRÜN-95: başarısız systemd birimi kuralı. Var olan sunuculara pasif
// eklenir (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (1 birim, 5 dk).
func init() {
	RegisterMigration(95, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'failed_units', 1, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'failed_units');
`)
}
