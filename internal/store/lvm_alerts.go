package store

// ÜRÜN-140: LVM thin pool doluluğu kuralı. Var olan sunuculara pasif eklenir
// (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile etkin alır (%90, 5 dk).
func init() {
	RegisterMigration(116, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'lvm_thin', 90, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'lvm_thin');
`)
}
