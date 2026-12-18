package metrics

import (
	"sort"
	"strconv"
	"strings"
)

// IPMISensor BMC sensörü (ÜRÜN-142): fan, sıcaklık, gerilim, güç kaynağı.
// Status: ok, nc (eşik uyarısı), cr (kritik), nr (kurtarılamaz).
type IPMISensor struct {
	Name   string   `json:"name"`
	Value  *float64 `json:"value,omitempty"` // ayrık (discrete) sensörde yok
	Unit   string   `json:"unit,omitempty"`
	Status string   `json:"status"`
}

// Bad sensör kritik ya da kurtarılamaz durumda mı (kuralın saydığı).
func (s IPMISensor) Bad() bool { return s.Status == "cr" || s.Status == "nr" }

// MaxIPMI örnekte taşınan en çok sensör.
const MaxIPMI = 96

// ipmiArgs ipmitool çağrısı: virgüllü çıktı, tüm SDR kayıtları.
var ipmiArgs = []string{"-c", "sdr", "list"}

// ipmiStatus ipmitool durum sözcüğünü ok/nc/cr/nr'ye indirger; okuma yoksa
// (ns) ya da bilinmiyorsa "".
func ipmiStatus(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	switch {
	case s == "ok":
		return "ok"
	case strings.HasSuffix(s, "nr"):
		return "nr"
	case strings.HasSuffix(s, "cr"):
		return "cr"
	case strings.HasSuffix(s, "nc"):
		return "nc"
	}
	return ""
}

// parseIPMI `ipmitool -c sdr list` çıktısını ayrıştırır. Satır biçimi:
// ad,değer,birim,durum (analog) ya da ad,0x01,durum / ad,0x01,discrete,durum
// (ayrık). Okuması olmayan (ns) sensörler atlanır; ad tekrar ederse ilki kalır.
func parseIPMI(out string) []IPMISensor {
	var list []IPMISensor
	seen := map[string]bool{}
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(line), ",")
		if len(f) < 3 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		name, st := f[0], ipmiStatus(f[len(f)-1])
		if name == "" || st == "" || seen[name] {
			continue
		}
		s := IPMISensor{Name: name, Status: st}
		if len(f) >= 4 && !strings.EqualFold(f[2], "discrete") {
			if v, err := strconv.ParseFloat(f[1], 64); err == nil {
				s.Value, s.Unit = &v, f[2]
			}
		}
		seen[name] = true
		list = append(list, s)
		if len(list) >= MaxIPMI {
			break
		}
	}
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}
