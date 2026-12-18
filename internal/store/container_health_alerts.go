package store

// ÜRÜN-129: Docker healthcheck "unhealthy" kuralı. Var olan sunuculara pasif
// varsayılan eklenir (yeni sunucular servers.DefaultRules ile etkin alır):
// en az 1 sağlıksız konteyner 3 dk (ad boş = herhangi bir konteyner).
func init() {
	RegisterMigration(108, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'container_health', 1, 3, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'container_health');
`)
}
