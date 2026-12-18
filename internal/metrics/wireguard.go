package metrics

import (
	"sort"
	"strconv"
	"strings"
	"time"
)

// WGPeer WireGuard eşinin son el sıkışma tazeliği (ÜRÜN-152). Özel ya da ön
// paylaşımlı anahtar taşınmaz; eş, açık anahtarının ilk 8 karakteriyle anılır.
type WGPeer struct {
	Iface     string `json:"iface"`
	Peer      string `json:"peer"`                // açık anahtarın ilk 8 karakteri
	Allowed   string `json:"allowed,omitempty"`   // allowed-ips (kısaltılmış)
	Age       int64  `json:"age"`                 // son el sıkışmadan beri sn; hiç yoksa ajanın eşi gördüğünden beri
	Never     bool   `json:"never,omitempty"`     // hiç el sıkışma yok
	Keepalive int    `json:"keepalive,omitempty"` // persistent-keepalive sn (0 = kapalı)
	RX        uint64 `json:"rx,omitempty"`
	TX        uint64 `json:"tx,omitempty"`
}

// Name kural konusu: arayüz/eş.
func (p WGPeer) Name() string { return p.Iface + "/" + p.Peer }

// MaxWGPeers örnekte taşınan en çok eş.
const MaxWGPeers = 64

// wgArgs `wg show all dump`: sekmeyle ayrılmış, arayüz satırı 5, eş satırı 9 alan.
var wgArgs = []string{"show", "all", "dump"}

// parseWGDump eş satırlarını çıkarır. now ve firstSeen (açık anahtar -> ilk
// görülme) hiç el sıkışmamış eşin yaşını ajanın gözlemine göre verir.
func parseWGDump(out string, now time.Time, firstSeen map[string]time.Time) []WGPeer {
	var list []WGPeer
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimRight(line, "\r"), "\t")
		if len(f) != 9 || f[0] == "" || len(f[1]) < 8 {
			continue
		}
		hs, err := strconv.ParseInt(f[5], 10, 64)
		if err != nil {
			continue
		}
		key := f[0] + "\t" + f[1]
		seen[key] = true
		p := WGPeer{Iface: f[0], Peer: f[1][:8]}
		if f[4] != "(none)" {
			p.Allowed = f[4]
		}
		p.RX, _ = strconv.ParseUint(f[6], 10, 64)
		p.TX, _ = strconv.ParseUint(f[7], 10, 64)
		if ka, err := strconv.Atoi(f[8]); err == nil {
			p.Keepalive = ka
		}
		if hs > 0 {
			p.Age = max(0, now.Unix()-hs)
		} else {
			p.Never = true
			if firstSeen != nil {
				t, ok := firstSeen[key]
				if !ok {
					t = now
					firstSeen[key] = t
				}
				p.Age = int64(now.Sub(t) / time.Second)
			}
		}
		list = append(list, p)
	}
	for k := range firstSeen {
		if !seen[k] {
			delete(firstSeen, k)
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name() < list[j].Name() })
	if len(list) > MaxWGPeers {
		list = list[:MaxWGPeers]
	}
	return list
}
