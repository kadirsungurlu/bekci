package metrics

import (
	"bytes"
	"context"
	"errors"
	"os/exec"
	"sync"
	"time"
)

var _ smartSource = (*systemSource)(nil)

// smartEvery SMART okuma aralığı: değerler yavaş değişir, smartctl her disk
// için komut gönderir (ÜRÜN-132).
const smartEvery = 30 * time.Minute

// smartCache son SMART okuması; okuma arka planda yapılır, toplama beklemez.
type smartCache struct {
	mu      sync.Mutex
	at      time.Time
	running bool
	list    []SmartDisk
	known   bool
}

func (s *systemSource) smartCache() *smartCache { return &s.smartC }

// smart diskleri smartctl ile okur (smartmontools 7+, JSON). smartctl yoksa ya
// da hiçbir disk okunamadıysa hata döner ve alan boş kalır (bilinmiyor).
// Docker ajanında HOST_ROOT chroot ile ana makinedeki smartctl çalıştırılır
// (aygıtlara erişim için --privileged ya da --device gerekir).
func (s *systemSource) smart(ctx context.Context) ([]SmartDisk, error) {
	c := s.smartCache()
	c.mu.Lock()
	defer c.mu.Unlock()
	if !c.running && (c.at.IsZero() || time.Since(c.at) >= smartEvery) {
		c.running = true
		go func() {
			list, known := s.readSmart(context.Background())
			c.mu.Lock()
			c.list, c.known, c.at, c.running = list, known, time.Now(), false
			c.mu.Unlock()
		}()
	}
	if !c.known {
		return nil, errors.New("smart: unknown")
	}
	return append([]SmartDisk{}, c.list...), nil
}

// smartRun smartctl'i yerelde ya da HOST_ROOT chroot'unda çalıştırır.
func (s *systemSource) smartRun(ctx context.Context, args ...string) (out []byte, code int, ok bool) {
	if s.root != "" {
		if !hostChrootAvailable(s.root) {
			return nil, 0, false
		}
		r := chrootRunner(s.root, "")(ctx, 20*time.Second, "smartctl", args...)
		if r.Missing {
			return nil, 0, false
		}
		return []byte(r.Out), r.Code, true
	}
	bin, err := exec.LookPath("smartctl")
	if err != nil {
		for _, p := range []string{"/usr/sbin/smartctl", "/sbin/smartctl"} {
			if _, e := exec.LookPath(p); e == nil {
				bin, err = p, nil
				break
			}
		}
		if err != nil {
			return nil, 0, false
		}
	}
	c, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	cmd := exec.CommandContext(c, bin, args...)
	cmd.Env = childEnv("LC_ALL=C")
	var buf bytes.Buffer
	cmd.Stdout = &buf
	err = cmd.Run()
	var ee *exec.ExitError
	switch {
	case err == nil:
	case errors.As(err, &ee):
		code = ee.ExitCode()
	default:
		return nil, 0, false
	}
	return buf.Bytes(), code, true
}

// readSmart tarar ve her diski okur. Uyuyan diskler uyandırılmaz (-n standby):
// o tur önceki değeri korunur.
func (s *systemSource) readSmart(ctx context.Context) ([]SmartDisk, bool) {
	out, code, ok := s.smartRun(ctx, "--scan-open", "-j")
	if !ok || code&1 != 0 {
		return nil, false
	}
	devs, err := parseSmartScan(out)
	if err != nil {
		return nil, false
	}
	prev := map[string]SmartDisk{}
	c := s.smartCache()
	c.mu.Lock()
	for _, d := range c.list {
		prev[d.Name] = d
	}
	c.mu.Unlock()
	list := []SmartDisk{}
	read := 0
	for _, d := range devs {
		b, rc, ok := s.smartRun(ctx, "-j", "-n", "standby", "-H", "-A", "-i", "-d", d.Type, d.Path)
		if !ok {
			continue
		}
		if rc&3 != 0 { // komut satırı hatası ya da aygıt açılamadı / uyuyor
			if p, had := prev[d.Name]; had {
				list = append(list, p)
			}
			continue
		}
		if disk, ok := parseSmartReport(d.Name, b); ok {
			list = append(list, disk)
			read++
		}
	}
	if read == 0 && len(list) == 0 && len(devs) > 0 {
		return nil, false // disk var ama hiçbiri okunamadı (yetki yok)
	}
	return sortSmart(list), true
}
