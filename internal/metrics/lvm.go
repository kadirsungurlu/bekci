package metrics

import (
	"sort"
	"strconv"
	"strings"
)

// LVMThin LVM thin pool doluluğu (ÜRÜN-140). Veri ya da metadata %100 olunca
// havuzdaki ince birimlere yazma durur (metadata dolarsa havuz salt okunura
// düşer ve onarım gerekir).
type LVMThin struct {
	Name string  `json:"name"`           // vg/lv
	Size uint64  `json:"size,omitempty"` // havuz boyutu, bayt
	Data float64 `json:"data"`           // veri doluluğu %
	Meta float64 `json:"meta"`           // metadata doluluğu %
}

// Pct havuzun kural değeri: veri ve metadata doluluğunun büyüğü.
func (t LVMThin) Pct() float64 { return max(t.Data, t.Meta) }

// MaxLVMThin örnekte taşınan en çok thin pool.
const MaxLVMThin = 32

// lvsArgs lvs çağrısı: başlıksız, ayraçlı, bayt birimli, yalnız gereken alanlar.
var lvsArgs = []string{"--noheadings", "--nosuffix", "--units", "b", "--separator", "|",
	"-o", "vg_name,lv_name,lv_attr,lv_size,data_percent,metadata_percent"}

// parseLVS lvs çıktısından thin pool satırlarını (lv_attr ilk harfi 't')
// çıkarır. Yüzdeler boş ya da okunamazsa satır atlanır (etkin olmayan havuz).
func parseLVS(out string) []LVMThin {
	var list []LVMThin
	for _, line := range strings.Split(out, "\n") {
		f := strings.Split(strings.TrimSpace(line), "|")
		if len(f) < 6 {
			continue
		}
		for i := range f {
			f[i] = strings.TrimSpace(f[i])
		}
		if f[0] == "" || f[1] == "" || !strings.HasPrefix(f[2], "t") {
			continue
		}
		data, err1 := strconv.ParseFloat(strings.ReplaceAll(f[4], ",", "."), 64)
		meta, err2 := strconv.ParseFloat(strings.ReplaceAll(f[5], ",", "."), 64)
		if err1 != nil || err2 != nil {
			continue
		}
		size, _ := strconv.ParseUint(f[3], 10, 64)
		list = append(list, LVMThin{Name: f[0] + "/" + f[1], Size: size, Data: pctVal(data), Meta: pctVal(meta)})
		if len(list) >= MaxLVMThin {
			break
		}
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	return list
}
