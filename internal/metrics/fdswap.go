package metrics

import (
	"strconv"
	"strings"
)

// ÜRÜN-118: açık dosya tanıtıcısı doluluğu (/proc/sys/fs/file-nr) ve swap
// giriş/çıkış hızı (/proc/vmstat pswpin/pswpout). Saf ayrıştırıcılar burada
// (her platformda derlenir), okuma source_linux.go'da.

// fdSwapSource dosya tanıtıcısı ve swap sayaçlarını verebilen kaynak (Linux).
// fdOK: file-nr okundu; swOK: vmstat'ta pswpin ve pswpout bulundu.
type fdSwapSource interface {
	fdSwap() (fdUsed, fdMax uint64, fdOK bool, swIn, swOut uint64, swOK bool)
}

// parseFileNr "ayrılan kullanılmayan en_çok" satırından kullanılanı
// (ayrılan - kullanılmayan) ve sınırı okur. Sınır 0 ise geçersiz.
func parseFileNr(b []byte) (used, maxN uint64, ok bool) {
	f := strings.Fields(string(b))
	if len(f) < 3 {
		return 0, 0, false
	}
	var v [3]uint64
	for i := range v {
		x, err := strconv.ParseUint(f[i], 10, 64)
		if err != nil {
			return 0, 0, false
		}
		v[i] = x
	}
	if v[2] == 0 {
		return 0, 0, false
	}
	used = v[0]
	if v[1] <= v[0] {
		used = v[0] - v[1]
	}
	return used, v[2], true
}

// parseVMStatSwap /proc/vmstat içinden pswpin ve pswpout sayaçlarını
// (açılıştan beri swap'tan okunan/yazılan sayfa) okur.
func parseVMStatSwap(b []byte) (in, out uint64, ok bool) {
	var hasIn, hasOut bool
	for _, ln := range strings.Split(string(b), "\n") {
		k, v, found := strings.Cut(ln, " ")
		if !found || (k != "pswpin" && k != "pswpout") {
			continue
		}
		x, err := strconv.ParseUint(strings.TrimSpace(v), 10, 64)
		if err != nil {
			return 0, 0, false
		}
		if k == "pswpin" {
			in, hasIn = x, true
		} else {
			out, hasOut = x, true
		}
	}
	return in, out, hasIn && hasOut
}

// swapRates iki okuma arasındaki sayfa/sn hızları; sayaç geri gittiyse
// (yeniden başlatma) bilinmiyor.
func swapRates(pIn, pOut, cIn, cOut uint64, dt float64) (in, out float64, ok bool) {
	if dt <= 0 || cIn < pIn || cOut < pOut {
		return 0, 0, false
	}
	return round2(float64(cIn-pIn) / dt), round2(float64(cOut-pOut) / dt), true
}
