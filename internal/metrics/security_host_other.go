//go:build !linux

package metrics

// hostSecEnv yalnız Linux'ta: kapsayıcıdaki ajan ana makine aracını chroot ile
// çalıştırır (security_host_linux.go). Diğer sistemlerde ortam değişmez.
func hostSecEnv(e *secEnv) func() { return func() {} }
