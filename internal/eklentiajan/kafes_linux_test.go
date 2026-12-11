package eklentiajan

import (
	"context"
	"os"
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
