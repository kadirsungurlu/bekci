package metrics

import "sort"

// winIfRow Windows MIB_IF_ROW2 satırının ÜRÜN-130w için gereken alanları
// (saf eşleme her platformda test edilsin diye ayrı).
type winIfRow struct {
	Alias     string
	Type      uint32 // IF_TYPE_*
	Flags     uint8  // InterfaceAndOperStatusFlags
	Admin     uint32 // AdminStatus (1 = açık)
	Oper      uint32 // OperStatus (1 = up)
	Media     uint32 // MediaConnectState (1 = bağlı)
	SpeedBits uint64 // ReceiveLinkSpeed (bit/sn; bilinmiyorsa ^0)
}

const (
	winIfFlagHardware  = 1 << 0
	winIfFlagFilter    = 1 << 1
	winIfFlagConnector = 1 << 2
	winIfTypeEthernet  = 6
	winIfTypeLAG       = 161 // NIC Teaming (IEEE 802.3ad)
)

// winLinks Linux readLinks karşılığı: kablolu fiziksel arayüzler (donanım,
// bağlayıcısı olan, süzgeç sürücüsü katmanı değil) ve NIC Teaming takımları;
// yönetimsel kapalı (devre dışı bırakılmış) arayüz bilerek kapatılmıştır,
// listeye girmez. Wi-Fi, sanal (Hyper-V vEthernet, VPN, loopback) sayılmaz.
// Aynı ad birden çok satırda görünürse (süzgeç katmanları) bir kez alınır.
func winLinks(rows []winIfRow) []NetLink {
	seen := map[string]bool{}
	out := []NetLink{}
	for _, r := range rows {
		if r.Alias == "" || seen[r.Alias] || r.Admin != 1 {
			continue
		}
		switch r.Type {
		case winIfTypeEthernet:
			if r.Flags&winIfFlagHardware == 0 || r.Flags&winIfFlagConnector == 0 || r.Flags&winIfFlagFilter != 0 {
				continue
			}
		case winIfTypeLAG:
			if r.Flags&winIfFlagFilter != 0 {
				continue
			}
		default:
			continue
		}
		seen[r.Alias] = true
		l := NetLink{Name: r.Alias}
		if r.Oper == 1 && r.Media == 1 {
			l.Up = true
			if r.SpeedBits > 0 && r.SpeedBits != ^uint64(0) {
				l.SpeedMbps = int(r.SpeedBits / 1_000_000)
			}
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > MaxNetLinks {
		out = out[:MaxNetLinks]
	}
	return out
}
