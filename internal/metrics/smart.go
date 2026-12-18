package metrics

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
)

// SMART disk sağlığı durumları (ÜRÜN-132). failed: diskin kendi sağlık
// değerlendirmesi başarısız; warning: bekleyen/düzeltilemeyen sektör, NVMe
// ortam hatası ya da kritik uyarı, aşınma >= %90; ok: sorun yok.
const (
	SmartOK      = "ok"
	SmartWarning = "warning"
	SmartFailed  = "failed"
)

// MaxSmart örnekte taşınan en çok disk.
const MaxSmart = 32

// SmartDisk bir diskin SMART özeti. Sayaçlar nil ise disk o alanı bildirmiyor.
type SmartDisk struct {
	Name        string   `json:"name"`            // sda, nvme0n1, megaraid0 ...
	Model       string   `json:"model,omitempty"` // model adı
	State       string   `json:"state"`           // ok | warning | failed
	TempC       *float64 `json:"temp_c,omitempty"`
	Reallocated *int64   `json:"reallocated,omitempty"` // yeniden atanmış sektör (ATA 5, SCSI büyüyen kusur listesi)
	Pending     *int64   `json:"pending,omitempty"`     // bekleyen sektör (ATA 197)
	Uncorrect   *int64   `json:"uncorrectable,omitempty"`
	MediaErrors *int64   `json:"media_errors,omitempty"` // NVMe
	UsedPct     *float64 `json:"used_pct,omitempty"`     // NVMe aşınma
	Detail      string   `json:"detail,omitempty"`       // sorunların kısa özeti
}

// Bad diskin dikkat isteyip istemediği (kural ve rozet).
func (d SmartDisk) Bad() bool { return d.State == SmartWarning || d.State == SmartFailed }

// smartScan "smartctl --scan-open -j" çıktısındaki aygıtlar.
type smartScan struct {
	Devices []struct {
		Name string `json:"name"`
		Type string `json:"type"`
	} `json:"devices"`
}

// smartDev taranan bir aygıt: smartctl'e verilecek yol ve tür, gösterilecek ad.
type smartDev struct{ Path, Type, Name string }

// parseSmartScan aygıt listesini çıkarır; ad yolun son parçası, denetleyici
// arkasındaki disklerde (megaraid,0 / sat+megaraid,1) tür ve numara.
func parseSmartScan(b []byte) ([]smartDev, error) {
	var s smartScan
	if err := json.Unmarshal(b, &s); err != nil {
		return nil, err
	}
	var out []smartDev
	seen := map[string]bool{}
	for _, d := range s.Devices {
		if !strings.HasPrefix(d.Name, "/") || d.Type == "" {
			continue
		}
		name := d.Name[strings.LastIndex(d.Name, "/")+1:]
		if i := strings.LastIndex(d.Type, ","); i > 0 {
			t := d.Type[:i]
			t = t[strings.LastIndex(t, "+")+1:]
			name = t + d.Type[i+1:]
		}
		if seen[name] || len(out) >= MaxSmart {
			continue
		}
		seen[name] = true
		out = append(out, smartDev{Path: d.Name, Type: d.Type, Name: name})
	}
	return out, nil
}

// smartReport "smartctl -j -H -A -i" çıktısının kullanılan alanları.
type smartReport struct {
	ModelName   string `json:"model_name"`
	ScsiModel   string `json:"scsi_model_name"`
	SmartStatus *struct {
		Passed bool `json:"passed"`
	} `json:"smart_status"`
	Temperature *struct {
		Current *float64 `json:"current"`
	} `json:"temperature"`
	ATA *struct {
		Table []struct {
			ID  int `json:"id"`
			Raw struct {
				Value int64 `json:"value"`
			} `json:"raw"`
		} `json:"table"`
	} `json:"ata_smart_attributes"`
	NVMe *struct {
		CriticalWarning int      `json:"critical_warning"`
		MediaErrors     *int64   `json:"media_errors"`
		PercentageUsed  *float64 `json:"percentage_used"`
	} `json:"nvme_smart_health_information_log"`
	GrownDefects *int64 `json:"scsi_grown_defect_list"`
}

// parseSmartReport bir diskin JSON raporundan özet çıkarır. Sağlık sonucu ve
// sıcaklık yoksa (aygıt açılamadı, desteklenmiyor) ok=false döner.
func parseSmartReport(name string, b []byte) (SmartDisk, bool) {
	var r smartReport
	if err := json.Unmarshal(b, &r); err != nil {
		return SmartDisk{}, false
	}
	d := SmartDisk{Name: name, Model: strings.TrimSpace(r.ModelName), State: SmartOK}
	if d.Model == "" {
		d.Model = strings.TrimSpace(r.ScsiModel)
	}
	if r.Temperature != nil && r.Temperature.Current != nil && *r.Temperature.Current > 0 {
		d.TempC = r.Temperature.Current
	}
	if r.SmartStatus == nil && d.TempC == nil && r.ATA == nil && r.NVMe == nil {
		return SmartDisk{}, false
	}
	var notes []string
	warn := func(s string) {
		if d.State == SmartOK {
			d.State = SmartWarning
		}
		notes = append(notes, s)
	}
	if r.SmartStatus != nil && !r.SmartStatus.Passed {
		d.State = SmartFailed
		notes = append(notes, "health FAILED")
	}
	if r.ATA != nil {
		for _, a := range r.ATA.Table {
			v := a.Raw.Value & 0xffffffff // üst baytlar bazı üreticilerde ek bilgi taşır
			switch a.ID {
			case 5:
				d.Reallocated = &v
			case 197:
				d.Pending = &v
			case 198:
				d.Uncorrect = &v
			}
		}
	}
	if r.GrownDefects != nil {
		d.Reallocated = r.GrownDefects
	}
	if n := r.NVMe; n != nil {
		d.MediaErrors = n.MediaErrors
		d.UsedPct = n.PercentageUsed
		if n.CriticalWarning != 0 {
			warn(fmt.Sprintf("critical_warning 0x%02x", n.CriticalWarning))
		}
	}
	if d.Reallocated != nil && *d.Reallocated > 0 {
		notes = append(notes, fmt.Sprintf("reallocated %d", *d.Reallocated))
	}
	if d.Pending != nil && *d.Pending > 0 {
		warn(fmt.Sprintf("pending %d", *d.Pending))
	}
	if d.Uncorrect != nil && *d.Uncorrect > 0 {
		warn(fmt.Sprintf("uncorrectable %d", *d.Uncorrect))
	}
	if d.MediaErrors != nil && *d.MediaErrors > 0 {
		warn(fmt.Sprintf("media_errors %d", *d.MediaErrors))
	}
	if d.UsedPct != nil && *d.UsedPct >= 90 {
		warn(fmt.Sprintf("wear %.0f%%", *d.UsedPct))
	}
	d.Detail = strings.Join(notes, ", ")
	return d, true
}

// sortSmart ada göre sıralar ve sınırlar.
func sortSmart(list []SmartDisk) []SmartDisk {
	sort.SliceStable(list, func(i, j int) bool { return list[i].Name < list[j].Name })
	if len(list) > MaxSmart {
		list = list[:MaxSmart]
	}
	return list
}
