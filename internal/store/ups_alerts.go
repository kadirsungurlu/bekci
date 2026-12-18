package store

// ÜRÜN-139: UPS akü modu kuralı. Var olan sunuculara pasif eklenir
// (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (1 UPS, 1 dk).
func init() {
	RegisterMigration(115, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'ups', 1, 1, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'ups');
`)
}
