package store

// ÜRÜN-131: kurulu ve TIME_WAIT TCP bağlantı sayısı kuralları. Var olan
// sunuculara pasif varsayılanlar eklenir (yeni sunucular servers.DefaultRules
// ile alır): tcp_estab 20000 10 dk, tcp_timewait 30000 10 dk.
func init() {
	RegisterMigration(110, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'tcp_estab', 20000, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'tcp_estab');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'tcp_timewait', 30000, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'tcp_timewait');
`)
}
