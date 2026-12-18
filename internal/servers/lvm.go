package servers

import "github.com/kadirsungurlu/bekci/internal/metrics"

// MetricLVMThin en dolu LVM thin pool'un doluluğu % (veri ya da metadata
// hangisi büyükse; ÜRÜN-140, Linux); mount = havuz adı süzgeci (vg/lv ya da
// yalnız lv; "" = herhangi biri).
const MetricLVMThin = "lvm_thin"

// worstThin süzgece uyan en dolu thin pool. Uyan havuz yoksa ok false.
func worstThin(list []metrics.LVMThin, filter string) (name string, pct float64, ok bool) {
	for _, t := range list {
		if filter != "" && t.Name != filter && !hasSuffixLV(t.Name, filter) {
			continue
		}
		if !ok || t.Pct() > pct {
			name, pct, ok = t.Name, t.Pct(), true
		}
	}
	return
}

// hasSuffixLV "vg/lv" adının lv kısmı süzgece eşit mi.
func hasSuffixLV(name, lv string) bool {
	return len(name) > len(lv) && name[len(name)-len(lv)-1] == '/' && name[len(name)-len(lv):] == lv
}
