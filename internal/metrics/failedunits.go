package metrics

import (
	"sort"
	"strings"
)

// parseFailedUnits "systemctl list-units --state=failed --plain --no-legend"
// çıktısından birim adlarını çıkarır. Bazı sürümler satır başına durum
// işareti (● ya da *) koyar; atlanır. Ad nokta içermeyen satırlar (uyarı,
// özet) alınmaz. Sonuç sıralı ve tekildir.
func parseFailedUnits(out string) []string {
	seen := map[string]bool{}
	list := []string{}
	for _, l := range strings.Split(out, "\n") {
		f := strings.Fields(l)
		if len(f) > 0 && (f[0] == "●" || f[0] == "*" || f[0] == "×") {
			f = f[1:]
		}
		if len(f) == 0 || !strings.Contains(f[0], ".") || seen[f[0]] {
			continue
		}
		seen[f[0]] = true
		list = append(list, f[0])
	}
	sort.Strings(list)
	if len(list) > MaxFailedUnits {
		list = list[:MaxFailedUnits]
	}
	return list
}
