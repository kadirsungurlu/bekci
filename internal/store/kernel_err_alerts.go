package store

// ÜRÜN-135b: çekirdek hata satırı kuralı. Var olan sunuculara pasif eklenir
// (yükseltmede beklenmedik olay açılmasın); yeni sunucular
// servers.DefaultRules ile ciddi türleri (io_error, fs_error, mce) etkin,
// hung_task/segfault pasif alır.
func init() {
	RegisterMigration(114, `
INSERT INTO server_alerts (probe_id, metric, mount, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'kernel_err', '', 1, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'kernel_err');
`)
}
