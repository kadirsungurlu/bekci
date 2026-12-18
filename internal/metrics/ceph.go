package metrics

import (
	"encoding/json"
	"sort"
	"strings"
)

// Ceph küme sağlığı (ÜRÜN-160): `ceph status -f json` özeti. Ajan yalnız
// /etc/ceph/ceph.conf bulunan makinede (Proxmox Ceph düğümü gibi) okur.
type Ceph struct {
	Health  string   `json:"health"`           // HEALTH_OK, HEALTH_WARN, HEALTH_ERR
	OSDs    int      `json:"osds"`             // toplam OSD
	OSDUp   int      `json:"osd_up"`           // ayakta OSD
	OSDIn   int      `json:"osd_in"`           // kümede (in) OSD
	Checks  []string `json:"checks,omitempty"` // etkin sağlık denetimi kodları, ör. OSD_DOWN
	Summary string   `json:"summary,omitempty"`
}

// MaxCephChecks örnekte taşınan en çok sağlık denetimi kodu.
const MaxCephChecks = 16

// Level sağlık düzeyi: 0 OK, 1 WARN, 2 ERR (bilinmeyen değer 1 sayılır).
func (c Ceph) Level() float64 {
	switch c.Health {
	case "HEALTH_OK":
		return 0
	case "HEALTH_ERR":
		return 2
	}
	return 1
}

// OSDDown ayakta olmayan OSD sayısı.
func (c Ceph) OSDDown() float64 { return float64(max(0, c.OSDs-c.OSDUp)) }

// cephArgs ceph çağrısı: bağlantı zaman aşımı kısa, JSON çıktı.
var cephArgs = []string{"--connect-timeout", "10", "status", "-f", "json"}

// parseCeph `ceph status -f json` çıktısını özetler. osdmap Pacific ve
// sonrasında düz, daha eskide osdmap.osdmap altındadır; ikisi de okunur.
func parseCeph(out []byte) (Ceph, bool) {
	var raw struct {
		Health struct {
			Status        string `json:"status"`
			OverallStatus string `json:"overall_status"`
			Checks        map[string]struct {
				Severity string `json:"severity"`
				Summary  struct {
					Message string `json:"message"`
				} `json:"summary"`
			} `json:"checks"`
		} `json:"health"`
		OSDMap struct {
			NumOSDs   *int `json:"num_osds"`
			NumUpOSDs int  `json:"num_up_osds"`
			NumInOSDs int  `json:"num_in_osds"`
			Inner     struct {
				NumOSDs   int `json:"num_osds"`
				NumUpOSDs int `json:"num_up_osds"`
				NumInOSDs int `json:"num_in_osds"`
			} `json:"osdmap"`
		} `json:"osdmap"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return Ceph{}, false
	}
	c := Ceph{Health: strings.TrimSpace(raw.Health.Status)}
	if c.Health == "" {
		c.Health = strings.TrimSpace(raw.Health.OverallStatus)
	}
	if !strings.HasPrefix(c.Health, "HEALTH_") {
		return Ceph{}, false
	}
	if raw.OSDMap.NumOSDs != nil {
		c.OSDs, c.OSDUp, c.OSDIn = *raw.OSDMap.NumOSDs, raw.OSDMap.NumUpOSDs, raw.OSDMap.NumInOSDs
	} else {
		in := raw.OSDMap.Inner
		c.OSDs, c.OSDUp, c.OSDIn = in.NumOSDs, in.NumUpOSDs, in.NumInOSDs
	}
	codes := make([]string, 0, len(raw.Health.Checks))
	for k := range raw.Health.Checks {
		codes = append(codes, k)
	}
	// Önce HEALTH_ERR denetimleri, sonra ad sırası.
	sort.Slice(codes, func(i, j int) bool {
		ei := raw.Health.Checks[codes[i]].Severity == "HEALTH_ERR"
		ej := raw.Health.Checks[codes[j]].Severity == "HEALTH_ERR"
		if ei != ej {
			return ei
		}
		return codes[i] < codes[j]
	})
	if len(codes) > MaxCephChecks {
		codes = codes[:MaxCephChecks]
	}
	if len(codes) > 0 {
		c.Checks = codes
		c.Summary = raw.Health.Checks[codes[0]].Summary.Message
	}
	return c, true
}
