package metrics

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

var _ lvmSource = (*systemSource)(nil)

// lvmEvery thin pool okuma aralığı: lvs fiziksel birimleri tarar, her
// toplamada çalıştırılmaz (ÜRÜN-140).
const lvmEvery = 5 * time.Minute

// lvmCache son lvs okuması; okuma arka planda yapılır, toplama beklemez.
type lvmCache struct {
	mu      sync.Mutex
	at      time.Time
	running bool
	list    []LVMThin
	known   bool
}

// lvmThin thin pool doluluğunu lvs ile okur. lvs yoksa ya da çalışmadıysa
// hata döner ve alan boş kalır (bilinmiyor). Docker ajanında HOST_ROOT
// chroot ile ana makinedeki lvs çalıştırılır.
func (s *systemSource) lvmThin(ctx context.Context) ([]LVMThin, error) {
	c := &s.lvmC
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running && (c.at.IsZero() || time.Since(c.at) >= lvmEvery) {
		c.running = true
		go func() {
			list, known := s.readLVM(context.Background())
			c.mu.Lock()
			if known || c.at.IsZero() {
				c.list, c.known = list, known
			}
			c.at, c.running = time.Now(), false
			c.mu.Unlock()
		}()
	}
	if !c.known {
		return nil, errors.New("lvm: unknown")
	}
	return append([]LVMThin{}, c.list...), nil
}

// readLVM lvs'i yerelde ya da HOST_ROOT chroot'unda çalıştırır.
func (s *systemSource) readLVM(ctx context.Context) ([]LVMThin, bool) {
	if s.root != "" {
		if !hostChrootAvailable(s.root) {
			return nil, false
		}
		r := chrootRunner(s.root, "")(ctx, 20*time.Second, "lvs", lvsArgs...)
		if r.Missing || r.Err != nil || r.Code != 0 {
			return nil, false
		}
		return nonNilLVM(parseLVS(r.Out)), true
	}
	bin, err := exec.LookPath("lvs")
	if err != nil {
		for _, p := range []string{"/usr/sbin/lvs", "/sbin/lvs"} {
			if _, e := exec.LookPath(p); e == nil {
				bin, err = p, nil
				break
			}
		}
		if err != nil {
			return nil, false
		}
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, lvsArgs...)
	cmd.Env = childEnv("LC_ALL=C", "LVM_SUPPRESS_FD_WARNINGS=1")
	out, err := cmd.Output()
	if err != nil {
		return nil, false
	}
	return nonNilLVM(parseLVS(string(out))), true
}

func nonNilLVM(l []LVMThin) []LVMThin {
	if l == nil {
		return []LVMThin{}
	}
	return l
}
