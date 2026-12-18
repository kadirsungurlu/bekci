package store

// ÜRÜN-164: OOM (bellek yetmeyince süreç öldürme) kuralı. Var olan sunuculara
// pasif eklenir (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile 1 / 10 dk etkin alır.
func init() {
	RegisterMigration(122, `
INSERT INTO server_alerts (probe_id, metric, mount, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'oom', '', 1, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'oom');
`)
}
