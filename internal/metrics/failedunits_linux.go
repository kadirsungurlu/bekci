package metrics

import (
	"context"
	"errors"
	"os/exec"
	"time"
)

var _ failedUnitsSource = (*systemSource)(nil)

// failedUnits durumu failed olan systemd birimlerini döndürür (ÜRÜN-95).
// Ajan konteynerde çalışıyorsa (HOST_ROOT) ana makinenin systemctl'i
// chroot ile çalıştırılır; olmazsa hata döner ve alan boş kalır.
func (s *systemSource) failedUnits(ctx context.Context) ([]string, error) {
	args := []string{"list-units", "--state=failed", "--all", "--plain", "--no-legend", "--no-pager"}
	if s.root != "" {
		out, ok := hostSystemctl(ctx, s.root, args...)
		if !ok {
			return nil, errors.New("host systemctl unavailable")
		}
		return parseFailedUnits(out), nil
	}
	bin, err := exec.LookPath("systemctl")
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = childEnv()
	out, err := cmd.Output()
	if err != nil {
		return nil, err // systemd çalışmıyor (init başka) ya da zaman aşımı
	}
	return parseFailedUnits(string(out)), nil
}
