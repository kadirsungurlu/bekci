package api

import (
	"os"
	"os/exec"
	"strings"
	"testing"
)

// TestAgentUnitSandboxSystemd ajan biriminin dosya sistemi sınırını gerçek
// systemd ile sınar: kök salt okunur, program dizini ve günlükler yazılabilir,
// ağ/yerel soket açılabilir. Root + systemd ister (BEKCI_TEST_SYSTEMD=1).
func TestAgentUnitSandboxSystemd(t *testing.T) {
	if os.Getenv("BEKCI_TEST_SYSTEMD") != "1" {
		t.Skip("BEKCI_TEST_SYSTEMD=1 değil")
	}
	props := []string{"NoNewPrivileges=yes", "PrivateTmp=yes", "CapabilityBoundingSet=CAP_NET_RAW CAP_DAC_READ_SEARCH",
		agentUnitProtectSystem, agentUnitReadWrite, "ProtectHome=read-only", "RestrictAddressFamilies=AF_UNIX AF_INET AF_INET6 AF_NETLINK"}
	run := func(script string) (string, error) {
		args := []string{"--quiet", "--wait", "--pipe", "--collect"}
		for _, p := range props {
			args = append(args, "-p", p)
		}
		out, err := exec.Command("systemd-run", append(args, "sh", "-c", script)...).CombinedOutput()
		return string(out), err
	}
	if out, err := run("touch /usr/local/bin/.bekci-unit-test && rm /usr/local/bin/.bekci-unit-test && touch /var/log/.bekci-unit-test && rm /var/log/.bekci-unit-test && touch /tmp/x"); err != nil {
		t.Fatalf("yazılabilir yollar: %v %s", err, out)
	}
	for _, p := range []string{"/etc/.bekci-unit-test", "/usr/bin/.bekci-unit-test", "/root/.bekci-unit-test", "/var/lib/.bekci-unit-test"} {
		if out, err := run("touch " + p); err == nil {
			exec.Command("rm", "-f", p).Run()
			t.Fatalf("%s yazılabilir olmamalı: %s", p, out)
		}
	}
	if out, err := run("cat /etc/hostname >/dev/null && ls /proc/net/tcp >/dev/null"); err != nil || strings.Contains(out, "denied") {
		t.Fatalf("okuma: %v %s", err, out)
	}
}
