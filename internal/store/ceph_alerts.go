package store

// ÜRÜN-160: Ceph küme sağlığı kuralları (sağlık HEALTH_ERR ve OSD down).
// Veri yalnız ceph.conf bulunan ajandan gelir; başka sunucuda kural hiç
// değerlendirilmez, bu yüzden var olan sunuculara da etkin eklenir.
func init() {
	RegisterMigration(121, `
INSERT INTO server_alerts (probe_id, metric, mount, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'ceph', '', 2, 5, 1, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'ceph' AND b.mount = '');
INSERT INTO server_alerts (probe_id, metric, mount, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'ceph', 'osd_down', 1, 5, 1, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'ceph' AND b.mount = 'osd_down');
`)
}
