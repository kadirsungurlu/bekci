package store

// ÜRÜN-126: konteyner bellek ve CPU kuralları. Var olan sunuculara pasif
// varsayılanlar eklenir (yeni sunucular servers.DefaultRules ile alır):
// container_mem %90 5 dk, container_cpu %90 10 dk (ad boş = en yüklü konteyner).
func init() {
	RegisterMigration(107, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'container_mem', 90, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'container_mem');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'container_cpu', 90, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'container_cpu');
`)
}
