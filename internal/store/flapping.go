package store

// 104: kararsızlık (flapping) algılama (ÜRÜN-114). flap_changes: pencerede bu
// kadar durum değişimi (çalışmıyor <-> çalışıyor) olursa izleyici "kararsız"
// sayılır, ara bildirimler bastırılır; flap_window_min dakika değişim olmazsa
// kararsızlık biter ve son durum tek bildirimle gider (0 = kapalı).
// Durum makinesi engine/flapping.go.
func init() {
	RegisterMigration(104, `
ALTER TABLE monitors ADD COLUMN flap_changes INTEGER NOT NULL DEFAULT 0;
ALTER TABLE monitors ADD COLUMN flap_window_min INTEGER NOT NULL DEFAULT 0`)
}

// Kararsızlık sınırları.
const (
	MinFlapChanges       = 3
	MaxFlapChanges       = 20
	DefaultFlapWindowMin = 30
	MinFlapWindowMin     = 5
	MaxFlapWindowMin     = 1440
)

// FlapWindow pencere (dakika); ayarlanmamışsa varsayılan.
func (m Monitor) FlapWindow() int {
	if m.FlapWindowMin <= 0 {
		return DefaultFlapWindowMin
	}
	return m.FlapWindowMin
}

// EventFlapping olay geçmişinde kararsızlık başladı/bitti kaydı
// (data: state start|end, changes, window_min).
const EventFlapping = "flapping"
