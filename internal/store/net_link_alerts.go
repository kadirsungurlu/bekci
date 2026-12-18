package store

// ÜRÜN-130: ağ arayüzü bağlantısı düştü kuralı. Var olan sunuculara da yeni
// sunuculara da pasif varsayılan (kullanılmayan ama açık bırakılmış arayüz
// yanlış alarm verebilir): en az 1 arayüz 2 dk bağlantısız (ad boş = herhangi).
func init() {
	RegisterMigration(109, `
INSERT INTO server_alerts (probe_id, metric, threshold, minutes, active, firing)
	SELECT DISTINCT probe_id, 'net_link', 1, 2, 0, 0 FROM server_alerts a
	WHERE NOT EXISTS (SELECT 1 FROM server_alerts b WHERE b.probe_id = a.probe_id AND b.metric = 'net_link');
`)
}
