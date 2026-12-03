//go:build linux

package metrics

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// Sahte kök: bağlantılar kök içinde izlenir (mutlak hedef kökün altında).
func TestRootLookPath(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "usr", "bin"), 0o755)
	os.MkdirAll(filepath.Join(root, "usr", "sbin"), 0o755)
	os.Symlink("usr/bin", filepath.Join(root, "bin")) // birleşik /usr
	os.WriteFile(filepath.Join(root, "usr", "bin", "dnf-3"), []byte("#!/bin/sh\n"), 0o755)
	os.Symlink("dnf-3", filepath.Join(root, "usr", "bin", "dnf"))
	os.Symlink("/usr/bin/dnf-3", filepath.Join(root, "usr", "sbin", "abs"))
	os.WriteFile(filepath.Join(root, "usr", "bin", "noexec"), nil, 0o644)
	os.Symlink("/etc/passwd", filepath.Join(root, "usr", "bin", "kacak")) // kök dışına çıkmaz
	os.Symlink("dongu", filepath.Join(root, "usr", "bin", "dongu"))

	for name, want := range map[string]string{"dnf": "/usr/sbin/abs", "dnf-3": "/usr/bin/dnf-3", "abs": "/usr/sbin/abs"} {
		got, ok := rootLookPath(root, name)
		if name == "dnf" {
			want = "/usr/bin/dnf"
		}
		if !ok || got != want {
			t.Fatalf("%s: %q %v", name, got, ok)
		}
	}
	for _, name := range []string{"noexec", "kacak", "dongu", "yok", "../x", ""} {
		if p, ok := rootLookPath(root, name); ok {
			t.Fatalf("%s bulunmamalı: %q", name, p)
		}
	}
	if p, _, ok := rootResolve(root, "/bin/dnf"); !ok || p != "/usr/bin/dnf-3" {
		t.Fatalf("resolve: %q %v", p, ok)
	}
}

func TestDnfHostArgs(t *testing.T) {
	root, work := t.TempDir(), t.TempDir()
	os.MkdirAll(filepath.Join(root, "var", "cache", "dnf", "baseos-1"), 0o755)
	os.WriteFile(filepath.Join(root, "var", "cache", "dnf", "packages.db"), nil, 0o644)
	e := secEnv{root: root, chroot: true, work: work}
	args := dnfHostArgs(e, "dnf")
	if !slices.Equal(args, []string{"--setopt=logdir=" + hostWorkFD, "--setopt=cachedir=" + hostWorkFD + "/dnfcache"}) {
		t.Fatalf("args: %v", args)
	}
	for _, n := range []string{"baseos-1", "packages.db"} {
		if l, err := os.Readlink(filepath.Join(work, "dnfcache", n)); err != nil || l != "/var/cache/dnf/"+n {
			t.Fatalf("gölge %s: %q %v", n, l, err)
		}
	}
	if a := dnfHostArgs(e, "dnf5"); len(a) != 3 || !strings.HasSuffix(a[2], "/dnf5cache") {
		t.Fatalf("dnf5: %v", a)
	}
	if dnfHostArgs(e, "yum") != nil || dnfHostArgs(secEnv{root: root, work: work}, "dnf") != nil ||
		dnfHostArgs(secEnv{root: root, chroot: true}, "dnf") != nil {
		t.Fatal("yum / chroot yok / çalışma dizini yok: argüman olmamalı")
	}
}

func TestUfwConfEnabled(t *testing.T) {
	root := t.TempDir()
	if _, ok := ufwConfEnabled(root); ok {
		t.Fatal("dosya yok")
	}
	os.MkdirAll(filepath.Join(root, "etc", "ufw"), 0o755)
	f := filepath.Join(root, "etc", "ufw", "ufw.conf")
	for body, want := range map[string]bool{"# x\nENABLED=yes\n": true, "ENABLED = \"no\"\n": false, "LOGLEVEL=low\n": false} {
		os.WriteFile(f, []byte(body), 0o644)
		if on, ok := ufwConfEnabled(root); !ok || on != want {
			t.Fatalf("%q: %v %v", body, on, ok)
		}
	}
}

func TestHostLocation(t *testing.T) {
	root := t.TempDir()
	if hostLocation(root) != nil {
		t.Fatal("dosya yok: nil")
	}
	b, err := os.ReadFile("/usr/share/zoneinfo/Europe/Istanbul")
	if err != nil {
		t.Skip("zoneinfo yok")
	}
	os.MkdirAll(filepath.Join(root, "etc"), 0o755)
	os.WriteFile(filepath.Join(root, "etc", "localtime"), b, 0o644)
	loc := hostLocation(root)
	if _, off := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC).In(loc).Zone(); off != 3*3600 {
		t.Fatalf("saat dilimi: %d", off)
	}
}

// chroot: ufw durum sorgusu yetkisiz düşerse ufw.conf; nft/iptables EPERM -> no_net_admin.
func TestSecFirewallChroot(t *testing.T) {
	root := t.TempDir()
	eperm := cmdResult{Code: 1, Stderr: "Operation not permitted"}
	f := &fakeSecEnv{tools: map[string]bool{"nft": true, "iptables": true},
		out: map[string]cmdResult{"nft -j": eperm, "iptables -S": {Code: 4, Stderr: "iptables: Permission denied (you must be root)"}}}
	e := f.env(root)
	e.chroot = true
	if got, note := secFirewall(context.Background(), e); got != nil || note != NoteNoNetAdmin {
		t.Fatalf("NET_ADMIN yok: %+v %q", got, note)
	}
	e.chroot = false // doğrudan kurulumda aynı hata "son sorgu başarısız"
	if _, note := secFirewall(context.Background(), e); note != NoteFailed {
		t.Fatalf("doğrudan: %q", note)
	}

	os.MkdirAll(filepath.Join(root, "etc", "ufw"), 0o755)
	os.WriteFile(filepath.Join(root, "etc", "ufw", "ufw.conf"), []byte("ENABLED=yes\n"), 0o644)
	f = &fakeSecEnv{tools: map[string]bool{"ufw": true, "nft": true}, out: map[string]cmdResult{"ufw status": {Code: 1, Stderr: "ERROR: You need to be root to run this script"}, "nft -j": eperm}}
	e = f.env(root)
	e.chroot = true
	got, note := secFirewall(context.Background(), e)
	if got == nil || !got.Active || got.Backend != FirewallUfw || note != NoteNoNetAdmin {
		t.Fatalf("ufw.conf: %+v %q", got, note)
	}
	// firewalld D-Bus ile çalışır, nft yetkisiz: durum + no_net_admin.
	f = &fakeSecEnv{tools: map[string]bool{"firewall-cmd": true, "nft": true}, out: map[string]cmdResult{"firewall-cmd --state": {Out: "running\n"}, "nft -j": eperm}}
	e = f.env(root)
	e.chroot = true
	if got, note = secFirewall(context.Background(), e); got == nil || got.Backend != FirewallFirewalld || !got.Active || note != NoteNoNetAdmin {
		t.Fatalf("firewalld: %+v %q", got, note)
	}
}

// Konteyner + kök bağlı + chroot yok: SSH dosyadan, oturumlar utmp'den, araç
// gerektirenler no_chroot.
func TestSecurityExtrasContainerNoChroot(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "var", "log"), 0o755)
	os.WriteFile(filepath.Join(root, "var", "log", "auth.log"), []byte(secFixture(t, "auth_debian.log")), 0o644)
	os.MkdirAll(filepath.Join(root, "run"), 0o755)
	os.WriteFile(filepath.Join(root, "run", "utmp"), utmpSample(), 0o644)
	now := authNow
	c := testCollector(t, "", &now)
	e := (&fakeSecEnv{}).env(root)
	e.container = true
	s := Security{Notes: map[string]string{}}
	c.securityExtras(context.Background(), e, now, &s)
	if s.Auth == nil || s.Auth.Source != "file" || len(s.Sessions) != 4 || s.Firewall != nil ||
		s.Notes[SecSectionFirewall] != NoteNoChroot || s.Notes[SecSectionAuth] != "" {
		t.Fatalf("dosyadan: %+v", s)
	}
	// Günlük dosyası ve utmp yok: neden kaynak yokluğu değil chroot.
	s = Security{Notes: map[string]string{}}
	e = (&fakeSecEnv{}).env(t.TempDir())
	e.container = true
	testCollector(t, "", &now).securityExtras(context.Background(), e, now, &s)
	if s.Notes[SecSectionAuth] != NoteNoChroot || s.Notes[SecSectionSessions] != NoteNoChroot {
		t.Fatalf("kaynak yok: %+v", s.Notes)
	}
	if n := (secEnv{container: true, root: root}).hostNote(); n != NoteNoChroot {
		t.Fatalf("hostNote: %q", n)
	}
	if n := (secEnv{container: true}).hostNote(); n != NoteNoHost {
		t.Fatalf("hostNote kök yok: %q", n)
	}
}

// Gerçek chroot (root ve CAP_SYS_CHROOT varsa): ana makinenin kendi kökünde true.
func TestChrootRunnerReal(t *testing.T) {
	if os.Geteuid() != 0 {
		t.Skip("root gerekir")
	}
	work := t.TempDir()
	r := chrootRunner("/", work)(context.Background(), 10*time.Second, "sh", "-c", `echo "$TMPDIR" > /proc/self/fd/3/x; echo ok`)
	if r.Missing {
		t.Skip("sh yok")
	}
	if r.Err != nil || strings.TrimSpace(r.Out) != "ok" {
		t.Fatalf("çalıştırma: %+v", r)
	}
	if b, _ := os.ReadFile(filepath.Join(work, "x")); strings.TrimSpace(string(b)) != hostWorkFD {
		t.Fatalf("çalışma dizini: %q", b)
	}
	if !hostChrootAvailable("/") {
		t.Fatal("chroot kullanılabilir olmalı")
	}
	if r := chrootRunner("/", "")(context.Background(), time.Second, "bekci-yok-komut"); !r.Missing {
		t.Fatalf("yok: %+v", r)
	}
}

// Ara dizindeki mutlak bağlantı ve ".." kökten kaçamaz.
func TestRootResolveEscape(t *testing.T) {
	root := t.TempDir()
	os.MkdirAll(filepath.Join(root, "usr", "lib64"), 0o755)
	os.WriteFile(filepath.Join(root, "usr", "lib64", "a"), nil, 0o644)
	os.Symlink("/usr/lib64", filepath.Join(root, "lib64"))
	os.Symlink("../../../../..", filepath.Join(root, "usr", "yukari"))
	if p, _, ok := rootResolve(root, "/lib64/a"); !ok || p != "/usr/lib64/a" {
		t.Fatalf("mutlak ara bağ: %q %v", p, ok)
	}
	if p, _, ok := rootResolve(root, "/usr/yukari/usr/lib64/a"); !ok || p != "/usr/lib64/a" {
		t.Fatalf("..: %q %v", p, ok)
	}
	if _, _, ok := rootResolve(root, "/usr/yukari/etc/passwd"); ok {
		t.Fatal("kök dışı bulunmamalı")
	}
}

// Konteyner, chroot yok, dpkg olmayan kök: yeniden başlatma bilinmiyor notu.
func TestRebootContainerNoChroot(t *testing.T) {
	root := t.TempDir()
	e := (&fakeSecEnv{}).env(root)
	e.container = true
	if r, note := osSecReboot(context.Background(), e); r != nil || note != NoteNoChroot {
		t.Fatalf("rpm kökü: %+v %q", r, note)
	}
	os.MkdirAll(filepath.Join(root, "var", "lib", "dpkg"), 0o755)
	os.WriteFile(filepath.Join(root, "var", "lib", "dpkg", "status"), nil, 0o644)
	if _, note := osSecReboot(context.Background(), e); note != "" {
		t.Fatalf("dpkg kökü: %q", note)
	}
	os.MkdirAll(filepath.Join(root, "run"), 0o755)
	os.WriteFile(filepath.Join(root, "run", "reboot-required"), nil, 0o644)
	if r, note := osSecReboot(context.Background(), e); !r.Required || note != "" {
		t.Fatalf("işaret: %+v %q", r, note)
	}
}
