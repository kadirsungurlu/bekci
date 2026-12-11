package eklentiajan

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/eklenti"
)

// TestMain test ikilisi kafes yardımcısı olarak da çalışır (/proc/self/exe).
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Args[1] == KafesArg {
		os.Exit(KafesGiris(os.Args[2:]))
	}
	os.Exit(m.Run())
}

func needKafes(t *testing.T) *Kafes {
	t.Helper()
	k := NewKafes()
	if k == nil {
		t.Skip("root gerekli")
	}
	return k
}

// TestKafes systemd kafesinin aynı özellik denetimi (kafesBody), D-Bus'sız.
func TestKafes(t *testing.T) {
	k := needKafes(t)
	if _, err := os.Stat("/etc/uptime-agent.env"); err != nil {
		os.WriteFile("/etc/uptime-agent.env", []byte("PROBE_TOKEN=gizli\n"), 0o600)
		defer os.Remove("/etc/uptime-agent.env")
	}
	o := k.Run(context.Background(), Spec{RunAs: "nobody", Body: []byte(kafesBody), Timeout: 20 * time.Second})
	if o.Err != nil || o.ExitCode != 0 {
		t.Fatalf("çalışmadı: %+v stderr=%s", o, o.Stderr)
	}
	r := eklenti.Parse("json", o.ExitCode, o.Stdout)
	got := map[string]float64{}
	for _, m := range r.Metrics {
		got[m.Name] = m.Value
	}
	want := map[string]float64{"etc_ro": 1, "var_ro": 1, "env_hidden": 1, "bekci_hidden": 1, "net_ifaces": 0, "uid": 65534, "tmp_ok": 1}
	for key, v := range want {
		if got[key] != v {
			t.Errorf("%s = %v, beklenen %v (çıktı %s)", key, got[key], v, o.Stdout)
		}
	}
	if got["pids"] > 10 {
		t.Errorf("PID ad alanı yok: %v süreç görünüyor", got["pids"])
	}
	// root + ağ: uid 0, ağ arayüzleri görünür, kök yine salt okunur.
	o = k.Run(context.Background(), Spec{RunAs: "root", Network: true, Body: []byte(kafesBody), Timeout: 20 * time.Second})
	r = eklenti.Parse("json", o.ExitCode, o.Stdout)
	got = map[string]float64{}
	for _, m := range r.Metrics {
		got[m.Name] = m.Value
	}
	if got["uid"] != 0 || got["etc_ro"] != 1 || got["net_ifaces"] < 1 {
		t.Errorf("root kafes: %s stderr=%s", o.Stdout, o.Stderr)
	}
	// root 000 dosyayı açabilir ama içerik boş (systemd InaccessiblePaths ile aynı).
	o = k.Run(context.Background(), Spec{RunAs: "root", Body: []byte("cat /etc/uptime-agent.env; ls -A /etc/bekci"), Timeout: 10 * time.Second})
	if strings.Contains(string(o.Stdout), "PROBE_TOKEN") || len(o.Stdout) > 0 {
		t.Errorf("root gizli yolu okudu: %q", o.Stdout)
	}
	// Ana makinede yazma izi kalmadı.
	if _, err := os.Stat("/etc/bekci-eklenti-yazma"); err == nil {
		os.Remove("/etc/bekci-eklenti-yazma")
		t.Error("kafes /etc'ye yazabildi")
	}
}

func TestKafesNagiosZamanAsimi(t *testing.T) {
	k := needKafes(t)
	o := k.Run(context.Background(), Spec{RunAs: "nobody", Body: []byte("echo 'CRITICAL - disk | kullanim=95%;80;90;0;100'; exit 2"), Timeout: 10 * time.Second})
	if o.ExitCode != 2 || len(o.Stdout) == 0 || o.TimedOut {
		t.Fatalf("nagios: %+v stderr=%s", o, o.Stderr)
	}
	start := time.Now()
	o = k.Run(context.Background(), Spec{RunAs: "nobody", Body: []byte("sleep 60 & sleep 60"), Timeout: 2 * time.Second})
	if !o.TimedOut || time.Since(start) > 15*time.Second {
		t.Fatalf("zaman aşımı: %+v (%v)", o, time.Since(start))
	}
	// Bağlam iptali tüm ad alanını öldürür.
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	start = time.Now()
	k.Run(ctx, Spec{RunAs: "nobody", Body: []byte("sleep 60"), Timeout: 30 * time.Second})
	if time.Since(start) > 10*time.Second {
		t.Fatalf("iptal geç: %v", time.Since(start))
	}
}

// TestKafesSeccomp kafeste seccomp süzgeci kurulu ve yasak çağrılar (unshare,
// mount) root eklentide de reddediliyor; sıradan komutlar çalışıyor.
func TestKafesSeccomp(t *testing.T) {
	k := needKafes(t)
	body := `grep '^Seccomp:' /proc/self/status; unshare -U true && echo UNSHARE_OK; mount -t tmpfs none /tmp 2>/dev/null && echo MOUNT_OK; ls / >/dev/null && echo LS_OK`
	o := k.Run(context.Background(), Spec{RunAs: "root", Body: []byte(body), Timeout: 10 * time.Second})
	out := string(o.Stdout)
	if !strings.Contains(out, "Seccomp:\t2") {
		t.Errorf("seccomp süzgeci yok: %q stderr=%s", out, o.Stderr)
	}
	if strings.Contains(out, "UNSHARE_OK") || strings.Contains(out, "MOUNT_OK") {
		t.Errorf("yasak çağrı geçti: %q", out)
	}
	if !strings.Contains(out, "LS_OK") {
		t.Errorf("sıradan komut çalışmadı: %q stderr=%s", out, o.Stderr)
	}
}

func TestCekirdekEnAz(t *testing.T) {
	for rel, want := range map[string]bool{
		"5.12.0": true, "5.15.0-91-generic": true, "6.1.0-27-amd64": true, "6.12.0-211.el10.x86_64": true,
		"5.11.22": false, "4.18.0-553.el8_10.x86_64": false, "3.10.0": false, "x": false, "": false,
	} {
		if got := cekirdekEnAz(rel, 5, 12); got != want {
			t.Errorf("%q: %v, beklenen %v", rel, got, want)
		}
	}
}

// Root ve tam yetkide kafes varsayılan seçilir (test ortamı 5.12+ çekirdek).
func TestKafesVarsayilan(t *testing.T) {
	needKafes(t)
	if ok, neden := KafesHazir(); !ok {
		t.Fatalf("KafesHazir false: %s", neden)
	}
	t.Setenv("PLUGIN_SANDBOX", "")
	if _, ok := NewScheduler(nil).Exec.(*Kafes); !ok {
		t.Fatal("varsayılan yürütücü kafes değil")
	}
	t.Setenv("PLUGIN_SANDBOX", "systemd")
	if _, ok := NewScheduler(nil).Exec.(*Kafes); ok {
		t.Fatal("PLUGIN_SANDBOX=systemd yine kafes seçti")
	}
}

// TestKafesCgroup gerçek Delegate=yes birimi: test ikilisi systemd-run ile
// devredilmiş birimde yeniden koşar (BEKCI_TEST_SYSTEMD=1, root), içeride
// kafes sınırlı alt gruba doğmalı, çatal bombası pids.max'ta durmalı ve grup
// çalıştırma sonunda silinmeli.
func TestKafesCgroup(t *testing.T) {
	if os.Getenv("BEKCI_KAFES_CG_IC") == "1" {
		kafesCgroupIc(t)
		return
	}
	needKafes(t)
	if os.Getenv("BEKCI_TEST_SYSTEMD") != "1" {
		t.Skip("BEKCI_TEST_SYSTEMD=1 değil")
	}
	exe, _ := os.Executable()
	out, err := exec.Command("systemd-run", "--quiet", "--wait", "--pipe", "--collect",
		"-p", "Delegate=yes", "-p", "MemoryMax=256M", "--setenv=BEKCI_KAFES_CG_IC=1",
		exe, "-test.run", "^TestKafesCgroup$", "-test.v").CombinedOutput()
	t.Logf("%s", out)
	if err != nil || !strings.Contains(string(out), "--- PASS: TestKafesCgroup") {
		t.Fatalf("birim içi test: %v", err)
	}
}

func kafesCgroupIc(t *testing.T) {
	k := needKafes(t)
	if err := kafesCg.hazirla(); err != nil {
		t.Fatalf("hazırla: %v", err)
	}
	body := `cg=$(cut -d: -f3 /proc/self/cgroup); d=/sys/fs/cgroup$cg
echo "yol=$cg mem=$(cat $d/memory.max) pids=$(cat $d/pids.max)"
(i=0; while [ $i -lt 100 ]; do sleep 2 & i=$((i+1)); done; wait) 2>/dev/null; sleep 3
echo "red=$(sed -n 's/^max //p' $d/pids.events)"`
	o := k.Run(context.Background(), Spec{RunAs: "root", Network: true, Body: []byte(body), Timeout: 20 * time.Second})
	s := string(o.Stdout)
	t.Logf("çıktı %q stderr %q", s, o.Stderr)
	if !strings.Contains(s, "/kafes-") || !strings.Contains(s, "mem=134217728") || !strings.Contains(s, "pids=64") {
		t.Errorf("kafes sınırlı grupta değil: %q", s)
	}
	// pids.events "max": pids.max yüzünden reddedilen çatal sayısı.
	var n int
	if i := strings.Index(s, "red="); i < 0 {
		t.Errorf("çatal sınırı ölçülmedi: %q", s)
	} else if _, err := fmt.Sscanf(s[i+4:], "%d", &n); err != nil || n < 1 {
		t.Errorf("çatal sınırı uygulanmadı: red=%d", n)
	}
	if kalan, _ := filepath.Glob(filepath.Join(kafesCg.kok, cgroupOnek+"*")); len(kalan) > 0 {
		t.Errorf("grup silinmedi: %v", kalan)
	}
	if me, _ := kendiCgroup(); me != kafesCg.kok {
		t.Errorf("kök %q / %q", me, kafesCg.kok)
	}
}
