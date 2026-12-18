package servers

import (
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

// MetricIPMI kritik (cr/nr) durumdaki BMC sensörü sayısı (ÜRÜN-142, Linux);
// mount = sensör adı süzgeci (büyük/küçük harf duyarsız parça, ör. "fan",
// "PS1"; "" = tümü).
const MetricIPMI = "ipmi"

// badIPMI süzgece uyan kritik sensörlerin adları.
func badIPMI(list []metrics.IPMISensor, filter string) []string {
	f := strings.ToLower(filter)
	var out []string
	for _, s := range list {
		if s.Bad() && (f == "" || strings.Contains(strings.ToLower(s.Name), f)) {
			out = append(out, s.Name)
		}
	}
	return out
}

// IPMIFilterValid sensör adı süzgeci: 1-64 karakter, harf, rakam, boşluk ve
// ._:/-+# (BMC sensör adlarında boşluk olur: "CPU1 Temp").
func IPMIFilterValid(f string) bool {
	if strings.TrimSpace(f) == "" || len(f) > 64 {
		return false
	}
	for _, r := range f {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9':
		case strings.ContainsRune(" ._:/-+#", r):
		default:
			return false
		}
	}
	return true
}
