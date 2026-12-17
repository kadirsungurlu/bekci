package store

// ÜRÜN-110: conntrack doluluğu ve TCP yeniden iletim kuralları. Var olan
// sunuculara pasif varsayılanlar eklenir (yeni sunucular servers.DefaultRules
// ile alır): conntrack 80 % 5 dk, tcp_retrans 5 % 10 dk.
func init() {
	RegisterMigration(99, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'conntrack', 80, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'conntrack');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'tcp_retrans', 5, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'tcp_retrans');
`)
}
