package store

// ÜRÜN-124: disk meşguliyeti ve G/Ç bekleme kuralları. Var olan sunuculara
// pasif varsayılanlar eklenir (yeni sunucular servers.DefaultRules ile alır):
// disk_busy %90 10 dk, disk_await 100 ms 10 dk.
func init() {
	RegisterMigration(106, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'disk_busy', 90, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'disk_busy');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'disk_await', 100, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'disk_await');
`)
}
