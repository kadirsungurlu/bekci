package store

// ÜRÜN-104: saat eşitlenmemiş kuralı. Var olan sunuculara pasif varsayılan
// eklenir (yeni sunucular servers.DefaultRules ile etkin alır): 1000 ms 15 dk.
func init() {
	RegisterMigration(98, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'clock', 1000, 15, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'clock');
`)
}
