package metrics

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"time"
)

var _ raidSource = (*systemSource)(nil)

// raid md dizileri (/proc/mdstat; Docker ajanında HOST_PROC) ve ZFS
// havuzlarının sağlığı (ÜRÜN-116). zpool ana makinede ise HOST_ROOT chroot
// ile çalıştırılır. İkisi de yoksa hata döner ve alan boş kalır (bilinmiyor).
func (s *systemSource) raid(ctx context.Context) ([]RaidArray, error) {
	var list []RaidArray
	known := false
	if b, err := os.ReadFile(s.proc + "/mdstat"); err == nil {
		known = true
		list = append(list, parseMdstat(string(b))...)
	}
	args := []string{"list", "-H", "-o", "name,health"}
	if s.root != "" {
		if hostChrootAvailable(s.root) {
			r := chrootRunner(s.root, "")(ctx, 10*time.Second, "zpool", args...)
			if !r.Missing && r.Err == nil && r.Code == 0 {
				known = true
				list = append(list, parseZpool(r.Out)...)
			}
		}
	} else if bin, err := exec.LookPath("zpool"); err == nil {
		c, cancel := context.WithTimeout(ctx, 10*time.Second)
		defer cancel()
		cmd := exec.CommandContext(c, bin, args...)
		cmd.Env = childEnv()
		if out, err := cmd.Output(); err == nil {
			known = true
			list = append(list, parseZpool(string(out))...)
		}
	}
	if !known {
		return nil, errors.New("raid: no mdstat or zpool")
	}
	if list == nil {
		list = []RaidArray{}
	}
	return sortRaid(list), nil
}
