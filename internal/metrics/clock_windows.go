//go:build windows

package metrics

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// w32tm sorgusu süreç açtığı için sonuç 5 dk saklanır.
var w32tmCache struct {
	sync.Mutex
	at     time.Time
	unsync bool
	errMs  float64
	err    error
}

// clockSync Windows Saat hizmetinin (W32Time) eşitleme durumu: `w32tm /query
// /status` (yetki istemez). Hizmet çalışmıyorsa komut hata koduyla döner:
// saat eşitlenmiyor demektir. Komut bulunamaz ya da zaman aşımına uğrarsa
// değer gönderilmez (kural değerlendirilmez).
func (s *systemSource) clockSync() (unsync bool, errMs float64, err error) {
	c := &w32tmCache
	c.Lock()
	defer c.Unlock()
	if !c.at.IsZero() && time.Since(c.at) < 5*time.Minute {
		return c.unsync, c.errMs, c.err
	}
	c.unsync, c.errMs, c.err = runW32tm()
	c.at = time.Now()
	return c.unsync, c.errMs, c.err
}

func runW32tm() (bool, float64, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	root := os.Getenv("SystemRoot")
	if root == "" {
		root = `C:\Windows`
	}
	cmd := exec.CommandContext(ctx, filepath.Join(root, "System32", "w32tm.exe"), "/query", "/status")
	cmd.SysProcAttr = &syscall.SysProcAttr{HideWindow: true, CreationFlags: 0x08000000} // CREATE_NO_WINDOW
	out, err := cmd.Output()
	if ctx.Err() != nil {
		return false, 0, ctx.Err()
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return true, w32tmUnsyncMs, nil
	}
	if err != nil {
		return false, 0, err
	}
	return w32tmClock(string(out))
}
