package eklentiajan

import (
	"bufio"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"golang.org/x/sys/unix"
)

// Kafes cgroup sınırı (GUV2-O4b B3): ajan birimi Delegate=yes ile
// çalışıyorsa (systemd devredilen cgroup'a trusted.delegate işareti koyar)
// ajan kendi süreçlerini <birim>/ajan yaprağına taşır ve her kafes
// çalıştırması için <birim>/kafes-N alt grubu açar: bellek, görev ve CPU
// sınırı çekirdekte uygulanır (rlimit yalnız süreç başınaydı; fork ile
// aşılabiliyordu). Devredilmemiş birimde, Docker ajanında ya da cgroup v1'de
// hiçbir şey yapılmaz: rlimit sürer. Toplam yine birimin MemoryMax'ı altında.
const (
	kafesBellek = 128 << 20       // memory.max
	kafesGorev  = 64              // pids.max
	kafesCPU    = "100000 100000" // cpu.max: en çok 1 çekirdek
	cgroupKok   = "/sys/fs/cgroup"
	cgroupAjan  = "ajan"
	cgroupOnek  = "kafes-"
)

type kafesCgroup struct {
	once sync.Once
	kok  string // devredilen birim grubu; "" = kullanılmıyor
	err  error
	n    atomic.Uint64
}

var kafesCg = &kafesCgroup{}

// hazirla bir kez: devri denetler, ajanı yaprağa taşır, denetleyicileri açar.
func (c *kafesCgroup) hazirla() error {
	c.once.Do(func() {
		kok, err := kendiCgroup()
		if err != nil {
			c.err = err
			return
		}
		if !devredilmis(kok) {
			c.err = errors.New("birim cgroup devri yok (Delegate=yes)")
			return
		}
		// Önceki ajan sürecinden kalan boş kafes grupları.
		if eski, _ := filepath.Glob(filepath.Join(kok, cgroupOnek+"*")); len(eski) > 0 {
			for _, d := range eski {
				unix.Rmdir(d)
			}
		}
		yaprak := filepath.Join(kok, cgroupAjan)
		if err := os.Mkdir(yaprak, 0o755); err != nil && !errors.Is(err, os.ErrExist) {
			c.err = err
			return
		}
		// "İç süreç yok" kuralı: denetleyici açmadan önce birimdeki tüm
		// süreçler (ajan ve o an çalışan alt süreçleri) yaprağa geçer.
		for i := 0; ; i++ {
			pids, err := satirlar(filepath.Join(kok, "cgroup.procs"))
			if err != nil {
				c.err = err
				return
			}
			if len(pids) == 0 {
				break
			}
			if i == 10 {
				c.err = errors.New("birim grubundaki süreçler taşınamadı")
				return
			}
			for _, p := range pids {
				os.WriteFile(filepath.Join(yaprak, "cgroup.procs"), []byte(p), 0)
			}
		}
		var acik []string
		for _, d := range []string{"memory", "pids", "cpu"} {
			if os.WriteFile(filepath.Join(kok, "cgroup.subtree_control"), []byte("+"+d), 0) == nil {
				acik = append(acik, d)
			}
		}
		if len(acik) < 2 || acik[0] != "memory" || acik[1] != "pids" {
			c.err = fmt.Errorf("cgroup denetleyicileri açılamadı (açık: %v)", acik)
			return
		}
		c.kok = kok
	})
	return c.err
}

// ac bir çalıştırma için sınırlı grup açar; fd CLONE_INTO_CGROUP içindir.
// kapat fd'yi kapatır ve grubu siler (süreçler çıkınca).
func (c *kafesCgroup) ac() (fd int, kapat func(), err error) {
	if err := c.hazirla(); err != nil {
		return -1, nil, err
	}
	dir := filepath.Join(c.kok, fmt.Sprintf("%s%d", cgroupOnek, c.n.Add(1)))
	if err := os.Mkdir(dir, 0o755); err != nil {
		return -1, nil, err
	}
	sil := func() {
		for i := 0; i < 40; i++ {
			if err := unix.Rmdir(dir); err == nil || errors.Is(err, unix.ENOENT) {
				return
			}
			time.Sleep(50 * time.Millisecond)
		}
	}
	yaz := func(ad, deger string, zorunlu bool) error {
		err := os.WriteFile(filepath.Join(dir, ad), []byte(deger), 0)
		if err != nil && zorunlu {
			return fmt.Errorf("%s: %w", ad, err)
		}
		return nil
	}
	for _, a := range []struct {
		ad, deger string
		zorunlu   bool
	}{
		{"memory.max", fmt.Sprint(kafesBellek), true},
		{"memory.swap.max", "0", false},
		{"memory.oom.group", "1", false},
		{"pids.max", fmt.Sprint(kafesGorev), true},
		{"cpu.max", kafesCPU, false},
	} {
		if err := yaz(a.ad, a.deger, a.zorunlu); err != nil {
			sil()
			return -1, nil, err
		}
	}
	fd, err = unix.Open(dir, unix.O_PATH|unix.O_DIRECTORY|unix.O_CLOEXEC, 0)
	if err != nil {
		sil()
		return -1, nil, err
	}
	return fd, func() { unix.Close(fd); sil() }, nil
}

// kendiCgroup cgroup v2 yolumuz (/proc/self/cgroup "0::/yol").
func kendiCgroup() (string, error) {
	s, err := satirlar("/proc/self/cgroup")
	if err != nil {
		return "", err
	}
	for _, l := range s {
		if yol, ok := strings.CutPrefix(l, "0::"); ok && yol != "/" {
			// Önceki hazirla ajanı yaprağa taşıdıysa (aynı süreç) üst grup.
			yol = strings.TrimSuffix(yol, "/"+cgroupAjan)
			return filepath.Join(cgroupKok, yol), nil
		}
	}
	return "", errors.New("cgroup v2 yolu yok")
}

// devredilmis systemd'nin devir işareti (v251+): trusted.delegate ya da
// user.delegate = "1".
func devredilmis(dir string) bool {
	buf := make([]byte, 8)
	for _, ad := range []string{"trusted.delegate", "user.delegate"} {
		if n, err := unix.Getxattr(dir, ad, buf); err == nil && string(buf[:n]) == "1" {
			return true
		}
	}
	return false
}

func satirlar(yol string) ([]string, error) {
	f, err := os.Open(yol)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	var out []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		if t := strings.TrimSpace(sc.Text()); t != "" {
			out = append(out, t)
		}
	}
	return out, sc.Err()
}
