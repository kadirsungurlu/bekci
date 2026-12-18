package store

// ÜRÜN-152: WireGuard eş tazeliği kuralı. Her sunucuya pasif eklenir; yeni
// sunucular da servers.DefaultRules ile pasif alır (10 dk, 2 dk): eşler çoğu
// zaman yalnız trafik varken el sıkışır, kural açıkça açılır.
func init() {
	RegisterMigration(119, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'wg_peer', 10, 2, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'wg_peer');
`)
}
