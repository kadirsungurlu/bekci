package metrics

import (
	"context"
	"strings"
	"testing"
	"time"
)

func TestFilterEnv(t *testing.T) {
	in := []string{"PATH=/bin", "PROBE_TOKEN=gizli", "PROBE_SERVER=https://p", "http_proxy=http://v:3128",
		"RELAY_KEY=x", "SMTP_PASSWORD=y", "GITHUB_TOKEN=z", "DATABASE_URL=postgres://u:p@h/d", "LANG=tr_TR.UTF-8"}
	got := strings.Join(filterEnv(in), " ")
	if got != "PATH=/bin http_proxy=http://v:3128 LANG=tr_TR.UTF-8" {
		t.Fatalf("ayıklanmış ortam: %q", got)
	}
}

func TestRunCmdNoProbeToken(t *testing.T) {
	t.Setenv("PROBE_TOKEN", "sahte-belirtec-123")
	r := runCmd(context.Background(), 5*time.Second, "env")
	if r.Missing {
		t.Skip("env yok")
	}
	if strings.Contains(r.Out, "sahte-belirtec-123") || !strings.Contains(r.Out, "LC_ALL=C") {
		t.Fatalf("alt süreç ortamı: %s", r.Out)
	}
}
