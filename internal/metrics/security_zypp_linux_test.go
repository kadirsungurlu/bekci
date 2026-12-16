//go:build linux

package metrics

import (
	"context"
	"strings"
	"testing"
	"time"
)

// B3b-6: ProtectSystem=strict altında /run salt okunur; zypper kilidi geçici
// dizine ZYPP_LOCKFILE_ROOT ile alınır. /run yazılabilir ya da chroot ise dokunulmaz.
func TestZypperLockFallback(t *testing.T) {
	old := zypperRunWritable
	defer func() { zypperRunWritable = old }()
	t.Setenv("TMPDIR", t.TempDir())

	var got []string
	e := secEnv{run: func(_ context.Context, _ time.Duration, name string, args ...string) cmdResult {
		got = append([]string{name}, args...)
		return cmdResult{Out: "<stream><update-status><update-list></update-list></update-status></stream>"}
	}}

	zypperRunWritable = func() bool { return true }
	zypperUpdates(context.Background(), e)
	if got[0] != "zypper" {
		t.Fatalf("yazılabilir /run: %v", got)
	}

	zypperRunWritable = func() bool { return false }
	zypperUpdates(context.Background(), e)
	if got[0] != "env" || !strings.HasPrefix(got[1], "ZYPP_LOCKFILE_ROOT=") || !strings.HasSuffix(got[1], "/bekci-zypp") || got[2] != "zypper" {
		t.Fatalf("salt okunur /run: %v", got)
	}

	e.chroot, e.root = true, "/host"
	zypperUpdates(context.Background(), e)
	if got[0] != "zypper" {
		t.Fatalf("chroot: %v", got)
	}
}
