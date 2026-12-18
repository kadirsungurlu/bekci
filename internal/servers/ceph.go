package servers

import (
	"fmt"
	"strings"

	"github.com/kadirsungurlu/bekci/internal/metrics"
)

// MetricCeph Ceph küme sağlığı (ÜRÜN-160, Linux, ajan ceph status). mount ""
// = sağlık düzeyi (0 OK, 1 WARN, 2 ERR; varsayılan eşik 2), mount
// CephOSDDown = ayakta olmayan OSD sayısı.
const MetricCeph = "ceph"

// CephOSDDown OSD down sayısını seçen kural süzgeci.
const CephOSDDown = "osd_down"

// CephFilterValid Ceph kuralı süzgeci geçerli mi ("" ya da osd_down).
func CephFilterValid(f string) bool { return f == "" || f == CephOSDDown }

func cephValue(c metrics.Ceph, mount string) float64 {
	if mount == CephOSDDown {
		return c.OSDDown()
	}
	return c.Level()
}

// cephSubject olay konusu: OSD kuralında "osd_down 2/12", sağlık kuralında
// durum ve etkin denetim kodları (ör. HEALTH_WARN OSD_DOWN, PG_DEGRADED).
func cephSubject(c metrics.Ceph, mount string) string {
	if mount == CephOSDDown {
		return fmt.Sprintf("%s %d/%d", CephOSDDown, int(c.OSDDown()), c.OSDs)
	}
	if len(c.Checks) == 0 {
		return c.Health
	}
	n := min(len(c.Checks), 4)
	s := c.Health + " " + strings.Join(c.Checks[:n], ", ")
	if len(c.Checks) > n {
		s += fmt.Sprintf(" +%d", len(c.Checks)-n)
	}
	return s
}
