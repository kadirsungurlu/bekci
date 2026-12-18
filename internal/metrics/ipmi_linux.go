package metrics

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"sync"
	"time"
)

var _ ipmiSource = (*systemSource)(nil)

// ipmiEvery BMC sensör okuma aralığı: ipmitool sdr birkaç saniye ile bir
// dakika arası sürebilir, her toplamada çalıştırılmaz (ÜRÜN-142).
const ipmiEvery = 5 * time.Minute

// ipmiCache son ipmitool okuması; okuma arka planda yapılır.
type ipmiCache struct {
	mu      sync.Mutex
	at      time.Time
	running bool
	list    []IPMISensor
	known   bool
}

// ipmiDevs BMC aygıt dosyaları (ipmi_devintf). Hiçbiri yoksa (sanal makine,
// BMC'siz kart) ipmitool hiç çalıştırılmaz.
var ipmiDevs = []string{"/dev/ipmi0", "/dev/ipmi/0", "/dev/ipmidev/0"}

func ipmiDevice(root string) bool {
	for _, d := range ipmiDevs {
		if _, err := os.Stat(d); err == nil {
			return true
		}
		if root != "" {
			if _, err := os.Stat(root + d); err == nil {
				return true
			}
		}
	}
	return false
}

// ipmi BMC sensörlerini ipmitool ile okur. Aygıt ya da ipmitool yoksa hata
// döner ve alan boş kalır (bilinmiyor).
func (s *systemSource) ipmi(ctx context.Context) ([]IPMISensor, error) {
	c := &s.ipmiC
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running && (c.at.IsZero() || time.Since(c.at) >= ipmiEvery) {
		c.running = true
		go func() {
			list, known := s.readIPMI(context.Background())
			c.mu.Lock()
			if known || c.at.IsZero() {
				c.list, c.known = list, known
			}
			c.at, c.running = time.Now(), false
			c.mu.Unlock()
		}()
	}
	if !c.known {
		return nil, errors.New("ipmi: unknown")
	}
	return append([]IPMISensor{}, c.list...), nil
}

// readIPMI ipmitool'u yerelde ya da HOST_ROOT chroot'unda çalıştırır.
func (s *systemSource) readIPMI(ctx context.Context) ([]IPMISensor, bool) {
	if !ipmiDevice(s.root) {
		return nil, false
	}
	if s.root != "" {
		if !hostChrootAvailable(s.root) {
			return nil, false
		}
		r := chrootRunner(s.root, "")(ctx, 90*time.Second, "ipmitool", ipmiArgs...)
		if r.Missing || r.Err != nil || r.Code != 0 {
			return nil, false
		}
		return nonNilIPMI(parseIPMI(r.Out)), true
	}
	bin, err := exec.LookPath("ipmitool")
	if err != nil {
		for _, p := range []string{"/usr/bin/ipmitool", "/usr/sbin/ipmitool"} {
			if _, e := os.Stat(p); e == nil {
				bin, err = p, nil
				break
			}
		}
		if err != nil {
			return nil, false
		}
	}
	c, cancel := context.WithTimeout(ctx, 90*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, ipmiArgs...)
	cmd.Env = childEnv("LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return nonNilIPMI(parseIPMI(string(out))), true
}

func nonNilIPMI(l []IPMISensor) []IPMISensor {
	if l == nil {
		return []IPMISensor{}
	}
	return l
}
