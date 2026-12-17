package store

// ÜRÜN-103: CPU iowait ve steal kuralları. Var olan sunuculara pasif
// varsayılanlar eklenir (yeni sunucular servers.DefaultRules ile alır):
// iowait 30 % 10 dk, steal 20 % 10 dk.
func init() {
	RegisterMigration(96, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'iowait', 30, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'iowait');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'steal', 20, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'steal');
`)
}
