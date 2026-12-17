package store

// ÜRÜN-118: açık dosya tanıtıcısı ve swap giriş/çıkış kuralları. Var olan
// sunuculara pasif varsayılanlar eklenir (yeni sunucular servers.DefaultRules
// ile alır): fd 80 % 5 dk, swap_io 1000 sayfa/sn 10 dk.
func init() {
	RegisterMigration(105, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'fd', 80, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'fd');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'swap_io', 1000, 10, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'swap_io');
`)
}
