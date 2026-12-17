package metrics

import (
	"strconv"
	"strings"
)

// ÜRÜN-110: conntrack tablo doluluğu ve TCP yeniden iletim oranı. Saf
// ayrıştırıcılar burada (her platformda derlenir), okuma source_linux.go'da.

// netStatSource conntrack ve TCP sayaçlarını verebilen kaynak (Linux).
// ctOK: conntrack modülü yüklü ve sayılar okundu; tcpOK: /proc/net/snmp okundu.
type netStatSource interface {
	netStat() (ct, ctMax uint64, ctOK bool, outSegs, retrans uint64, tcpOK bool)
}

// parseConntrackStat /proc/net/stat/nf_conntrack çıktısından tablo girdi
// sayısını verir: başlıkta "entries" sütunu, değerler onaltılık; her CPU
// satırı aynı genel sayıyı taşır, ilk veri satırı yeter.
func parseConntrackStat(b []byte) (uint64, bool) {
	lines := strings.Split(strings.TrimSpace(string(b)), "\n")
	if len(lines) < 2 {
		return 0, false
	}
	col := -1
	for i, h := range strings.Fields(lines[0]) {
		if h == "entries" {
			col = i
			break
		}
	}
	f := strings.Fields(lines[1])
	if col < 0 || col >= len(f) {
		return 0, false
	}
	v, err := strconv.ParseUint(f[col], 16, 64)
	return v, err == nil
}

// parseUintFile tek sayı içeren /proc/sys dosyası.
func parseUintFile(b []byte) (uint64, bool) {
	v, err := strconv.ParseUint(strings.TrimSpace(string(b)), 10, 64)
	return v, err == nil
}

// parseTCPSnmp /proc/net/snmp içindeki "Tcp:" başlık/değer satır çiftinden
// OutSegs ve RetransSegs sayaçlarını okur.
func parseTCPSnmp(b []byte) (outSegs, retrans uint64, ok bool) {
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
		var gotO, gotR bool
		for i, h := range head {
			if i >= len(f) {
				break
			}
			v, err := strconv.ParseUint(f[i], 10, 64)
			if err != nil {
				continue
			}
			switch h {
			case "OutSegs":
				outSegs, gotO = v, true
			case "RetransSegs":
				retrans, gotR = v, true
			}
		}
		return outSegs, retrans, gotO && gotR
	}
	return 0, 0, false
}

// retransPct iki okuma arasında giden TCP kesimlerinin yeniden iletilen payı
// (%). Sayaç geriye gittiyse (yeniden başlatma) ok=false; trafik yoksa 0.
func retransPct(prevOut, prevRe, curOut, curRe uint64) (float64, bool) {
	if curOut < prevOut || curRe < prevRe {
		return 0, false
	}
	dOut, dRe := curOut-prevOut, curRe-prevRe
	if dOut == 0 {
		return 0, true
	}
	p := float64(dRe) / float64(dOut) * 100
	if p > 100 {
		p = 100
	}
	return round2(p), true
}
