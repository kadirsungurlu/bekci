package store

// ÜRÜN-163: Docker Swarm eksik kopya kuralı. Veri yalnız Swarm yöneticisindeki
// ajandan gelir (başka sunucuda kural hiç değerlendirilmez); bu yüzden var olan
// sunuculara da açık eklenir: 1 eksik kopya 5 dk sürerse olay.
func init() {
	RegisterMigration(120, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'swarm_replicas', 1, 5, 1, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'swarm_replicas');
`)
}
