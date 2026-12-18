package store

// ÜRÜN-142: kritik BMC sensörü kuralı. Var olan sunuculara pasif eklenir
// (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (1 sensör, 2 dk).
func init() {
	RegisterMigration(117, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'ipmi', 1, 2, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'ipmi');
`)
}
