package eklentiajan

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"golang.org/x/sys/unix"
)

// KafesArg ajan ikilisinin kendini kafes yardımcısı olarak çalıştırdığı
// gizli ilk argüman (GUV2-O4b). uygulama.Main ve paket testleri bunu görünce
// KafesGiris'e döner.
const KafesArg = "__bekci-kafes"

// Kafes systemd-run/D-Bus gerektirmeyen yürütücü: eklentiyi ajan kendisi
// çatallar. Yeni bağlama, PID, IPC, UTS (ağsızsa ağ) ad alanı; kök salt
// okunur (özyinelemeli), /tmp ayrı, gizli yollar örtülü, nobody, no_new_privs,
// rlimit. Ajanın kendi yetkisinin üstüne çıkamaz. Kalan (GUV2-O4b devamı):
// seccomp süzgeci, cgroup bellek/CPU/görev sınırı (rlimit yaklaşık).
type Kafes struct {
	Exe string // ajan ikilisi; boşsa /proc/self/exe
}

// NewKafes Linux + root ise yürütücü, değilse nil.
func NewKafes() *Kafes {
	if os.Geteuid() != 0 {
		return nil
	}
	return &Kafes{}
}

// Run yardımcıyı yeni ad alanlarında başlatır. Yardımcı PID 1 olduğundan
// öldürülünce ad alanındaki tüm süreçler de ölür.
func (k *Kafes) Run(ctx context.Context, s Spec) Outcome {
	exe := k.Exe
	if exe == "" {
		exe = "/proc/self/exe"
	}
	sec := max(int(s.Timeout/time.Second), 1)
	net := "0"
	flags := uintptr(unix.CLONE_NEWNS | unix.CLONE_NEWPID | unix.CLONE_NEWIPC | unix.CLONE_NEWUTS)
	if s.Network {
		net = "1"
	} else {
		flags |= unix.CLONE_NEWNET
	}
	cmd := exec.Command(exe, KafesArg, s.RunAs, strconv.Itoa(sec), net)
	cmd.Env = []string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"}
	cmd.SysProcAttr = &syscall.SysProcAttr{Cloneflags: flags, Pdeathsig: syscall.SIGKILL}
	return runWait(ctx, cmd, s, nil)
}

// KafesGiris yardımcı tarafı: argümanlar runAs, süre (sn), ağ (0/1). Kafesi
// kurar ve wrapper'ı exec eder; yalnız hata olursa döner (çıkış kodu 125).
func KafesGiris(args []string) int {
	if err := kafesKur(args); err != nil {
		fmt.Fprintln(os.Stderr, "kafes:", err)
	}
	return 125
}

func kafesKur(args []string) error {
	if len(args) != 3 {
		return errors.New("argüman")
	}
	runAs, net := args[0], args[2] == "1"
	sec, err := strconv.Atoi(args[1])
	if err != nil || sec < 1 {
		return errors.New("süre")
	}
	// no_new_privs iş parçacığına bağlı: exec aynı iş parçacığından.
	runtime.LockOSThread()
	if os.Getpid() != 1 {
		return errors.New("PID ad alanı yok")
	}
	if err := unix.Mount("", "/", "", unix.MS_REC|unix.MS_PRIVATE, ""); err != nil {
		return fmt.Errorf("özel bağlama: %w", err)
	}
	// ProtectSystem=strict + ProtectHome=read-only karşılığı: tüm ağaç salt okunur.
	ro := &unix.MountAttr{Attr_set: unix.MOUNT_ATTR_RDONLY | unix.MOUNT_ATTR_NOSUID}
	if err := unix.MountSetattr(-1, "/", unix.AT_RECURSIVE, ro); err != nil {
		return fmt.Errorf("salt okunur kök (çekirdek >= 5.12): %w", err)
	}
	for _, d := range []string{"/tmp", "/var/tmp", "/dev/shm"} {
		if st, err := os.Stat(d); err == nil && st.IsDir() {
			if err := unix.Mount("tmpfs", d, "tmpfs", unix.MS_NOSUID|unix.MS_NODEV, "mode=1777,size=16m"); err != nil {
				return fmt.Errorf("%s: %w", d, err)
			}
		}
	}
	if err := unix.Mount("proc", "/proc", "proc", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
		return fmt.Errorf("proc: %w", err)
	}
	// ProtectKernelTunables: /proc/sys ve sysrq salt okunur.
	for _, p := range []string{"/proc/sys", "/proc/sysrq-trigger"} {
		if err := unix.Mount(p, p, "", unix.MS_BIND, ""); err != nil {
			return fmt.Errorf("%s: %w", p, err)
		}
		if err := unix.Mount("", p, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
			return fmt.Errorf("%s ro: %w", p, err)
		}
	}
	if !net {
		// Yeni ağ ad alanının sysfs'i: ana makinenin arayüzleri görünmez.
		if err := unix.Mount("sysfs", "/sys", "sysfs", unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, ""); err != nil {
			return fmt.Errorf("sysfs: %w", err)
		}
	}
	// Gizli dosyalar için okunamaz (000) boş dosya: geçici tmpfs'te kurulur,
	// bağlandıktan sonra tmpfs ayrılır (bağlar dosyayı tutar).
	if err := unix.Mount("tmpfs", "/tmp", "tmpfs", unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "mode=700,size=4k"); err != nil {
		return fmt.Errorf("örtü: %w", err)
	}
	const ortu = "/tmp/ortu"
	if err := os.WriteFile(ortu, nil, 0); err != nil {
		return fmt.Errorf("örtü: %w", err)
	}
	for _, p := range hidden {
		st, err := os.Lstat(p)
		switch {
		case err != nil:
			continue
		case st.IsDir():
			err = unix.Mount("tmpfs", p, "tmpfs", unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "mode=000,size=4k")
		default:
			if err = unix.Mount(ortu, p, "", unix.MS_BIND, ""); err == nil {
				err = unix.Mount("", p, "", unix.MS_BIND|unix.MS_REMOUNT|unix.MS_RDONLY|unix.MS_NOSUID|unix.MS_NODEV|unix.MS_NOEXEC, "")
			}
		}
		if err != nil {
			return fmt.Errorf("gizle %s: %w", p, err)
		}
	}
	if err := unix.Unmount("/tmp", unix.MNT_DETACH); err != nil {
		return fmt.Errorf("örtü: %w", err)
	}
	// ProtectKernelModules: root eklentide de modül yükleme yetkisi düşer.
	for _, c := range []uintptr{unix.CAP_SYS_MODULE, unix.CAP_SYS_BOOT} {
		if err := unix.Prctl(unix.PR_CAPBSET_DROP, c, 0, 0, 0); err != nil {
			return fmt.Errorf("yetki düşürme: %w", err)
		}
	}
	for _, l := range []struct {
		r int
		v uint64
	}{
		{unix.RLIMIT_CORE, 0},
		{unix.RLIMIT_CPU, uint64(sec + stopSec)},
		{unix.RLIMIT_DATA, 128 << 20},
		{unix.RLIMIT_FSIZE, 64 << 20},
		{unix.RLIMIT_NOFILE, 256},
	} {
		if err := unix.Setrlimit(l.r, &unix.Rlimit{Cur: l.v, Max: l.v}); err != nil {
			return fmt.Errorf("rlimit %d: %w", l.r, err)
		}
	}
	if runAs != "root" {
		if err := unix.Setgroups(nil); err != nil {
			return fmt.Errorf("setgroups: %w", err)
		}
		if err := syscall.Setgid(65534); err != nil {
			return fmt.Errorf("setgid: %w", err)
		}
		if err := syscall.Setuid(65534); err != nil {
			return fmt.Errorf("setuid: %w", err)
		}
	}
	if err := unix.Prctl(unix.PR_SET_NO_NEW_PRIVS, 1, 0, 0, 0); err != nil {
		return fmt.Errorf("no_new_privs: %w", err)
	}
	if err := kafesSeccomp(); err != nil {
		return err
	}
	if err := os.Chdir("/"); err != nil {
		return err
	}
	return syscall.Exec("/bin/sh", []string{"sh", "-c", fmt.Sprintf(wrapper, stopSec, sec)},
		[]string{"PATH=/usr/sbin:/usr/bin:/sbin:/bin", "LC_ALL=C"})
}
