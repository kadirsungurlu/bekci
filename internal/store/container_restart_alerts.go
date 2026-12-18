package store

// ÜRÜN-144: konteyner yeniden başlama döngüsü kuralı. Var olan sunuculara
// pasif eklenir (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile 3 / 15 dk etkin alır.
func init() {
	RegisterMigration(118, `
INSERT INTO server_alerts (probe_id, metric, mount, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'container_restart', '', 3, 15, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'container_restart');
`)
}
