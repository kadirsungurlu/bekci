package metrics

import (
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// MaxNetLinks örnekte taşınan en çok arayüz bağlantı durumu.
const MaxNetLinks = 32

// NetLink fiziksel bir ağ arayüzünün bağlantı durumu (ÜRÜN-130): Up kablo/
// bağlantı var (operstate down, lowerlayerdown, notpresent değil), SpeedMbps
// bağlantı hızı (Mbit/sn; bilinmiyor ya da bağlantı yoksa 0).
type NetLink struct {
	Name      string `json:"name"`
	Up        bool   `json:"up"`
	SpeedMbps int    `json:"speed,omitempty"`
}

// linkSource arayüz bağlantı durumlarını okuyabilen kaynak (Linux sysfs).
type linkSource interface {
	links() ([]NetLink, error)
}

// readLinks classNet (HOST_SYS/class/net) altındaki arayüzlerden keep'in
// kabul ettiği, fiziksel (device bağı) ya da bond olan ve yönetimsel olarak
// açık (flags IFF_UP) olanların durumu. Yönetimsel kapalı arayüz bilerek
// kapatılmıştır, listeye girmez. Ada göre sıralı, en çok MaxNetLinks.
func readLinks(classNet string, keep func(string) bool) ([]NetLink, error) {
	ents, err := os.ReadDir(classNet)
	if err != nil {
		return nil, err
	}
	read := func(dev, f string) string {
		b, _ := os.ReadFile(filepath.Join(dev, f))
		return strings.TrimSpace(string(b))
	}
	out := []NetLink{}
	for _, e := range ents {
		name := e.Name()
		if !keep(name) {
			continue
		}
		dev := filepath.Join(classNet, name)
		if !fileExists(filepath.Join(dev, "device")) && !fileExists(filepath.Join(dev, "bonding")) {
			continue
		}
		flags, err := strconv.ParseUint(strings.TrimPrefix(read(dev, "flags"), "0x"), 16, 32)
		if err != nil || flags&1 == 0 {
			continue
		}
		l := NetLink{Name: name}
		switch read(dev, "operstate") {
		case "down", "lowerlayerdown", "notpresent":
		default:
			l.Up = true
			if sp, err := strconv.Atoi(read(dev, "speed")); err == nil && sp > 0 {
				l.SpeedMbps = sp
			}
		}
		out = append(out, l)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	if len(out) > MaxNetLinks {
		out = out[:MaxNetLinks]
	}
	return out, nil
}
