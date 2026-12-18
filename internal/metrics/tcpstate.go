package metrics

import (
	"strconv"
	"strings"
)

// ÜRÜN-131: TCP bağlantı durumu sayıları. /proc/net/tcp{,6} satır satır
// okunmaz (yoğun sunucuda yüz binlerce satır); çekirdeğin hazır sayaçları
// kullanılır: /proc/net/snmp Tcp CurrEstab (ESTABLISHED + CLOSE_WAIT, v4+v6)
// ve /proc/net/sockstat "TCP: ... tw N" (ağ ad alanındaki tüm TIME_WAIT).

// tcpStateSource kurulu ve TIME_WAIT bağlantı sayılarını verebilen kaynak (Linux).
type tcpStateSource interface {
	tcpStates() (estab, timeWait uint64, estabOK, twOK bool)
}

// parseTCPCurrEstab /proc/net/snmp içindeki "Tcp:" başlık/değer satır
// çiftinden CurrEstab değerini okur.
func parseTCPCurrEstab(b []byte) (uint64, bool) {
	var head []string
	for _, ln := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(ln, "Tcp:") {
			continue
		}
		f := strings.Fields(ln)[1:]
		if head == nil {
			head = f
			continue
		}
		for i, h := range head {
			if h == "CurrEstab" && i < len(f) {
				v, err := strconv.ParseUint(f[i], 10, 64)
				return v, err == nil
			}
		}
		return 0, false
	}
	return 0, false
}

// parseSockstatTW /proc/net/sockstat "TCP: inuse 5 orphan 0 tw 12 alloc 7
// mem 1" satırından tw değerini okur.
func parseSockstatTW(b []byte) (uint64, bool) {
	for _, ln := range strings.Split(string(b), "\n") {
		if !strings.HasPrefix(ln, "TCP:") {
			continue
		}
		f := strings.Fields(ln)[1:]
		for i := 0; i+1 < len(f); i += 2 {
			if f[i] == "tw" {
				v, err := strconv.ParseUint(f[i+1], 10, 64)
				return v, err == nil
			}
		}
		return 0, false
	}
	return 0, false
}
