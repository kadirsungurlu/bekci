package store

// ÜRÜN-117: PSI bellek ve G/Ç baskısı kuralları. Var olan sunuculara pasif
// varsayılanlar eklenir (yeni sunucular servers.DefaultRules ile alır):
// psi_mem 10 % 10 dk, psi_io 20 % 10 dk.
func init() {
	RegisterMigration(103, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'psi_mem', 10, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'psi_mem');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'psi_io', 20, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'psi_io');
`)
}
