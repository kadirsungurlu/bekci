//go:build linux

package metrics

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Docker ajanında ana makine aracıyla toplama. Ajan kapsayıcıda çalışıyor ve
// ana makinenin kökü HOST_ROOT'a bağlıysa (kurulum komutu: -v /:/host:ro,rslave
// -e HOST_ROOT=/host) paket yöneticisi, journalctl, firewall-cmd, systemctl
// gibi araçlar ana makinenin kendi ikilileriyle, chroot(HOST_ROOT) içinde
// çalıştırılır. Bağ salt okunur olduğundan araçların yazmak istediği günlük ve
// kilit dosyaları kapsayıcının geçici dizinine yönlendirilir: dizin alt sürece
// 3 numaralı tanıtıcı olarak verilir, chroot içinden /proc/self/fd/3 yoluyla
// erişilir (ana makinede hiçbir dosya değişmez). chroot için CAP_SYS_CHROOT
// gerekir (Docker varsayılanında var).

// hostPATH chroot içindeki araçların arandığı dizinler.
const hostPATH = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// hostWorkFD chroot içinden kapsayıcıdaki yazılabilir çalışma dizini.
const hostWorkFD = "/proc/self/fd/3"

// chrootOK kök başına chroot denemesinin sonucu (yetki ajan ömrü boyunca değişmez).
var chrootOK sync.Map // string -> bool

// hostChrootAvailable kökte chroot ile araç çalıştırılabiliyor mu (ilk çağrıda
// kökün true komutu denenir, sonuç saklanır).
func hostChrootAvailable(root string) bool {
	if root == "" {
		return false
	}
	if v, ok := chrootOK.Load(root); ok {
		return v.(bool)
	}
	r := chrootRunner(root, "")(context.Background(), 10*time.Second, "true")
	ok := !r.Missing && r.Err == nil && r.Code == 0
	chrootOK.Store(root, ok)
	return ok
}

// rootResolve kök içindeki yolu bileşen bileşen, bağlantıları kök içinde
// izleyerek çözer (mutlak bağlantı hedefi kökün altında yorumlanır, ".." kökü
// aşamaz). Var olan yolu (bağlantısız) ya da false döndürür.
func rootResolve(root, p string) (string, os.FileInfo, bool) {
	rest := strings.Split(strings.TrimPrefix(path.Clean("/"+p), "/"), "/")
	cur, hops := "/", 0
	var fi os.FileInfo
	for len(rest) > 0 {
		c := rest[0]
		rest = rest[1:]
		if c == "" || c == "." {
			continue
		}
		next := path.Join(cur, c) // ".." kökte durur
		st, err := os.Lstat(root + next)
		if err != nil {
			return "", nil, false
		}
		if st.Mode()&os.ModeSymlink == 0 {
			cur, fi = next, st
			continue
		}
		if hops++; hops > 40 {
			return "", nil, false
		}
		t, err := os.Readlink(root + next)
		if err != nil {
			return "", nil, false
		}
		if path.IsAbs(t) {
			cur = "/"
		}
		rest = append(strings.Split(t, "/"), rest...)
	}
	if fi == nil {
		st, err := os.Lstat(root + "/")
		if err != nil {
			return "", nil, false
		}
		fi = st
	}
	return cur, fi, true
}

// rootLookPath komutu kökün PATH dizinlerinde arar; chroot içindeki yolu döndürür.
func rootLookPath(root, name string) (string, bool) {
	if root == "" || name == "" || strings.Contains(name, "/") {
		return "", false
	}
	for _, dir := range strings.Split(hostPATH, ":") {
		p := dir + "/" + name
		if _, fi, ok := rootResolve(root, p); ok && fi.Mode().IsRegular() && fi.Mode()&0o111 != 0 {
			return p, true
		}
	}
	return "", false
}

// chrootRunner komutu chroot(root) içinde kabuksuz, LC_ALL=C ile çalıştırır.
// work verilmişse alt sürece 3 numaralı tanıtıcı olarak açılır (hostWorkFD).
func chrootRunner(root, work string) func(ctx context.Context, timeout time.Duration, name string, args ...string) cmdResult {
	return func(ctx context.Context, timeout time.Duration, name string, args ...string) cmdResult {
		p, ok := rootLookPath(root, name)
		if !ok {
			return cmdResult{Missing: true, Err: exec.ErrNotFound}
		}
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()
		cmd := exec.CommandContext(ctx, p, args...)
		cmd.SysProcAttr = &syscall.SysProcAttr{Chroot: root}
		cmd.Dir = "/"
		cmd.Env = []string{"PATH=" + hostPATH, "LC_ALL=C", "LANG=C", "HOME=/root"}
		if work != "" {
			f, err := os.Open(work)
			if err != nil {
				return cmdResult{Err: err}
			}
			defer f.Close()
			cmd.ExtraFiles = []*os.File{f}
			// apt geçici dosyasını (InRelease imza denetimi) TMPDIR'e yazar; kök salt okunur.
			cmd.Env = append(cmd.Env, "TMPDIR="+hostWorkFD)
		}
		var out, serr bytes.Buffer
		cmd.Stdout, cmd.Stderr = &out, &serr
		cmd.WaitDelay = 2 * time.Second
		err := cmd.Run()
		r := cmdResult{Out: out.String(), Stderr: serr.String()}
		var ee *exec.ExitError
		switch {
		case ctx.Err() != nil:
			r.Err = ctx.Err()
		case errors.As(err, &ee):
			r.Code = ee.ExitCode()
		case err != nil:
			r.Err = err
		}
		return r
	}
}

// hostSecEnv kapsayıcıdaki ajan için ana makine ortamını kurar: chroot
// kullanılabiliyorsa araçlar kökte çalışır (container=false, chroot=true).
// Dönen işlev çalışma dizinini siler.
func hostSecEnv(e *secEnv) func() {
	e.loc = hostLocation(e.root)
	e.alive = func(pid int) bool { return pid > 0 && fileExists(e.root+"/proc/"+strconv.Itoa(pid)) }
	if !hostChrootAvailable(e.root) {
		e.look = func(string) bool { return false }
		return func() {}
	}
	work, err := os.MkdirTemp("", "bekci-host-")
	if err != nil {
		work = ""
	}
	root := e.root
	e.container, e.chroot, e.work = false, true, work
	e.run = chrootRunner(root, work)
	e.look = func(n string) bool { _, ok := rootLookPath(root, n); return ok }
	return func() {
		if work != "" {
			os.RemoveAll(work)
		}
	}
}

// hostLocation ana makinenin saat dilimi (kök/etc/localtime; yoksa nil).
func hostLocation(root string) *time.Location {
	b, err := os.ReadFile(root + "/etc/localtime")
	if err != nil {
		return nil
	}
	loc, err := time.LoadLocationFromTZData("host", b)
	if err != nil {
		return nil
	}
	return loc
}

// hostSystemctl kapsayıcıdaki ajan için systemctl'i ana makinede çalıştırır
// (envanter servisleri). chroot yoksa ok=false.
func hostSystemctl(ctx context.Context, root string, args ...string) (string, bool) {
	if !hostChrootAvailable(root) {
		return "", false
	}
	r := chrootRunner(root, "")(ctx, 10*time.Second, "systemctl", args...)
	if r.Missing || r.Err != nil || r.Code != 0 {
		return "", false
	}
	return r.Out, true
}
