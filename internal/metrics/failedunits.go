package metrics

import (
	"path"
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

// winSvc Windows hizmet denetleyicisinden okunan bir hizmetin özeti.
type winSvc struct {
	Name    string
	Stopped bool // durum SERVICE_STOPPED
	Auto    bool // başlangıç türü otomatik (gecikmeli dahil)
	Trigger bool // tetiklemeli başlatma (olay olunca kendisi açılır)
}

// winSelfStopping otomatik başladığı hâlde işini bitirip kendiliğinden duran
// bilinen hizmetler (yanlış alarm vermesin). Kalıp path.Match biçiminde,
// büyük/küçük harf duyarsız.
var winSelfStopping = []string{
	"gupdate", "gupdatem", "edgeupdate", "edgeupdatem", "googleupdaterservice*",
	"googleupdaterinternalservice*", "sppsvc", "remoteregistry", "mapsbroker",
	"tiledatamodelsvc", "clr_optimization_*",
}

// winStoppedAuto otomatik başlaması gerekip durmuş hizmet adlarını döndürür
// (ÜRÜN-125): tetiklemeli ve kendiliğinden duran bilinen hizmetler hariç.
// Sonuç sıralı, tekil, en çok MaxFailedUnits.
func winStoppedAuto(list []winSvc) []string {
	seen := map[string]bool{}
	out := []string{}
next:
	for _, s := range list {
		if !s.Stopped || !s.Auto || s.Trigger || s.Name == "" || seen[s.Name] {
			continue
		}
		low := strings.ToLower(s.Name)
		for _, p := range winSelfStopping {
			if ok, _ := path.Match(p, low); ok {
				continue next
			}
		}
		seen[s.Name] = true
		out = append(out, s.Name)
	}
	sort.Strings(out)
	if len(out) > MaxFailedUnits {
		out = out[:MaxFailedUnits]
	}
	return out
}
