package store

// ÜRÜN-115: ağ arayüzü hata ve düşürülen paket kuralları. Var olan sunuculara
// pasif varsayılanlar eklenir (yeni sunucular servers.DefaultRules ile alır):
// net_err 10 paket/sn 5 dk, net_drop 100 paket/sn 5 dk.
func init() {
	RegisterMigration(101, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'net_err', 10, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'net_err');
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'net_drop', 100, 5, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'net_drop');
`)
}
