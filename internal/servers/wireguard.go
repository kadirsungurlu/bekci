package servers

import (
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

// MetricWGPeer en bayat WireGuard eşinin son el sıkışmadan beri geçen süresi,
// dakika (ÜRÜN-152, Linux). mount = süzgeç: arayüz ("wg0") ya da arayüz/açık
// anahtar başı ("wg0/AbCd1234"); "" = tüm eşler. Hiç el sıkışmamış eş yalnız
// persistent-keepalive açıksa ya da süzgeçle açıkça seçilmişse sayılır (yol
// savaşçısı istemciler bağlanmadıkça alarm vermesin); yaşı ajanın eşi ilk
// gördüğü andan ölçülür.
const MetricWGPeer = "wg_peer"

// stalestWG süzgece uyan en bayat eş: ad ve yaş (dk). Uyan eş yoksa ok false.
func stalestWG(list []metrics.WGPeer, filter string) (name string, mins float64, ok bool) {
	for _, p := range list {
		if !wgMatch(p, filter) {
			continue
		}
		if p.Never && p.Keepalive <= 0 && filter == "" {
			continue
		}
		v := float64(p.Age) / 60
		if !ok || v > mins {
			name, mins, ok = p.Name(), v, true
		}
	}
	return
}

func wgMatch(p metrics.WGPeer, filter string) bool {
	if filter == "" || filter == p.Iface {
		return true
	}
	iface, key, found := strings.Cut(filter, "/")
	return found && iface == p.Iface && key != "" && (strings.HasPrefix(p.Peer, key) || strings.HasPrefix(key, p.Peer))
}

// WGFilterValid süzgeç: 1-64 karakter; harf, rakam ve ._:-/+= (base64 anahtar).
func WGFilterValid(f string) bool {
	if f == "" || len(f) > 64 {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune("._:-/+=", r):
		default:
			return false
		}
	}
	return true
}
