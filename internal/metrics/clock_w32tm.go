package metrics

import (
	"errors"
	"math"
	"strconv"
	"strings"
)

// w32tmClock `w32tm /query /status` çıktısını yorumlar. Etiketler Windows'un
// diline göre çevrildiği için (ör. Almanca "Sprungindikator") satırlar adıyla
// değil sırasıyla okunur: 1 Leap Indicator, 2 Stratum, 3 Precision, 4 Root
// Delay, 5 Root Dispersion, 6 ReferenceId, 7 Last Successful Sync Time,
// 8 Source. Ondalık ayırıcı virgül olabilir.
//
// Eşitlenmemiş: sıçrama göstergesi 3 (NTP "alarm"). Hata tahmini RFC 5905 kök
// uzaklığı: gecikme/2 + dağılım (ms).
func w32tmClock(out string) (unsync bool, errMs float64, err error) {
	var vals []string
	for _, ln := range strings.Split(out, "\n") {
		if i := strings.IndexByte(ln, ':'); i > 0 {
			vals = append(vals, strings.TrimSpace(ln[i+1:]))
		}
	}
	if len(vals) < 5 {
		return false, 0, errors.New("w32tm: beklenmeyen çıktı")
	}
	leap, ok := leadNum(vals[0])
	if !ok {
		return false, 0, errors.New("w32tm: sıçrama göstergesi okunamadı")
	}
	delay, ok1 := leadNum(vals[3])
	disp, ok2 := leadNum(vals[4])
	if !ok1 || !ok2 {
		return false, 0, errors.New("w32tm: kök gecikme/dağılım okunamadı")
	}
	unsync = leap == 3
	if len(vals) >= 8 {
		src := strings.ToLower(vals[7])
		if strings.Contains(src, "local cmos clock") || strings.Contains(src, "free-running") {
			unsync = true
		}
	}
	errMs = math.Round((max(delay, 0)/2+max(disp, 0))*1e6) / 1000
	if unsync {
		errMs = max(errMs, w32tmUnsyncMs)
	}
	return unsync, errMs, nil
}

// w32tmUnsyncMs eşitlenmemiş saat için bildirilen hata: Linux çekirdeğinin
// eşitlenmemişte büyüttüğü maxerror üst sınırıyla aynı (16 sn).
const w32tmUnsyncMs = 16000

// leadNum metnin başındaki sayıyı okur ("0.0312500s", "7,7500000s", "3(not
// synchronized)").
func leadNum(s string) (float64, bool) {
	end := 0
	for end < len(s) && (s[end] >= '0' && s[end] <= '9' || s[end] == '.' || s[end] == ',' || (end == 0 && s[end] == '-')) {
		end++
	}
	if end == 0 {
		return 0, false
	}
	v, err := strconv.ParseFloat(strings.ReplaceAll(s[:end], ",", "."), 64)
	return v, err == nil
}
