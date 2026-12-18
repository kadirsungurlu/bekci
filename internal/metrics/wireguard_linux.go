package metrics

import (
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

var _ wgSource = (*systemSource)(nil)

// wgState hiç el sıkışmamış eşlerin ilk görülme zamanı (ÜRÜN-152).
type wgState struct {
	mu        sync.Mutex
	firstSeen map[string]time.Time
}

// wireguard eşleri `wg show all dump` ile okur (root ya da CAP_NET_ADMIN).
// wg yoksa ya da arayüz okunamadıysa hata döner, alan boş kalır (bilinmiyor).
// Docker ajanında HOST_ROOT bağlıysa ana makinedeki wg chroot ile çalışır
// (ağ ad alanı için --network host gerekir).
func (s *systemSource) wireguard(ctx context.Context) ([]WGPeer, error) {
	out, ok := s.readWG(ctx)
	if !ok {
		return nil, errors.New("wireguard: unknown")
	}
	c := &s.wgC
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.firstSeen == nil {
		c.firstSeen = map[string]time.Time{}
	}
	l := parseWGDump(out, time.Now(), c.firstSeen)
	if l == nil {
		l = []WGPeer{}
	}
	return l, nil
}

func (s *systemSource) readWG(ctx context.Context) (string, bool) {
	if s.root != "" {
		if !hostChrootAvailable(s.root) {
			return "", false
		}
		r := chrootRunner(s.root, "")(ctx, 5*time.Second, "wg", wgArgs...)
		if r.Missing || r.Err != nil || r.Code != 0 {
			return "", false
		}
		return r.Out, true
	}
	bin, err := exec.LookPath("wg")
	if err != nil {
		for _, p := range []string{"/usr/bin/wg", "/usr/sbin/wg", "/usr/local/bin/wg"} {
			if _, e := exec.LookPath(p); e == nil {
				bin, err = p, nil
				break
			}
		}
		if err != nil {
			return "", false
		}
	}
	c, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, wgArgs...)
	cmd.Env = childEnv("LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", false
	}
	return string(out), true
}
