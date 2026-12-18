package metrics

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"time"
)

var _ cephSource = (*systemSource)(nil)

// cephEvery küme durumu okuma aralığı (ÜRÜN-160); ceph status monitörlere
// bağlanır, her toplamada çalıştırılmaz.
const cephEvery = 5 * time.Minute

// cephCache son ceph status okuması; okuma arka planda yapılır.
type cephCache struct {
	mu      sync.Mutex
	at      time.Time
	running bool
	val     Ceph
	known   bool
}

// ceph küme sağlığını okur. ceph.conf yoksa, ceph yoksa ya da monitörlere
// ulaşılamadıysa hata döner ve alan boş kalır (bilinmiyor). Docker ajanında
// HOST_ROOT chroot ile ana makinedeki ceph çalıştırılır.
func (s *systemSource) ceph(ctx context.Context) (Ceph, error) {
	c := &s.cephC
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running && (c.at.IsZero() || time.Since(c.at) >= cephEvery) {
		c.running = true
		go func() {
			v, known := s.readCeph(context.Background())
			c.mu.Lock()
			c.val, c.known = v, known
			c.at, c.running = time.Now(), false
			c.mu.Unlock()
		}()
	}
	if !c.known {
		return Ceph{}, errors.New("ceph: unknown")
	}
	v := c.val
	v.Checks = append([]string(nil), v.Checks...)
	return v, nil
}

// readCeph ceph status'u yerelde ya da HOST_ROOT chroot'unda çalıştırır.
func (s *systemSource) readCeph(ctx context.Context) (Ceph, bool) {
	if _, err := os.Stat(filepath.Join(s.root, "/etc/ceph/ceph.conf")); err != nil {
		return Ceph{}, false
	}
	if s.root != "" {
		if !hostChrootAvailable(s.root) {
			return Ceph{}, false
		}
		r := chrootRunner(s.root, "")(ctx, 30*time.Second, "ceph", cephArgs...)
		if r.Missing || r.Err != nil || r.Code != 0 {
			return Ceph{}, false
		}
		return parseCeph([]byte(r.Out))
	}
	bin, err := exec.LookPath("ceph")
	if err != nil {
		return Ceph{}, false
	}
	c, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, cephArgs...)
	cmd.Env = childEnv("LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return Ceph{}, false
	}
	return parseCeph(out)
}
