package metrics

// Çekirdek NTP durumu sabitleri (linux/timex.h); test edilebilsin diye
// platformdan bağımsız.
const (
	staUnsync = 0x0040 // STA_UNSYNC
	timeError = 5      // TIME_ERROR (adjtimex dönüşü)
)

// clockState adjtimex sonucunu yorumlar: eşitlenmemiş mi ve tahmini en büyük
// hata (ms). Eşitlenmemiş saatte çekirdek maxerror'u 16 sn'ye kadar büyütür.
func clockState(state int, status int32, maxerrUs int64) (unsync bool, errMs float64, err error) {
	unsync = state == timeError || status&staUnsync != 0
	return unsync, float64(max(maxerrUs, 0)) / 1000, nil
}
