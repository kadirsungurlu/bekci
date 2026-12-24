//go:build unix

package check

import (
	"syscall"
	"testing"
)

// closedPort bağlantıyı reddeden bir port döner. Soket bağlanır (bind) ama
// dinlemez: çekirdek bağlantıya RST ile yanıt verir ve port test bitene dek
// ayrılmış kalır. Önceki yöntem (dinle, kapat, numarayı dön) yarışlıydı:
// paralel bir test aynı portu açınca "kapalı" port HTTP yanıtı veriyordu
// (CI 51552668408: redis "HTTP/1.1 400 Bad Request" okudu).
func closedPort(t *testing.T) int {
	t.Helper()
	fd, err := syscall.Socket(syscall.AF_INET, syscall.SOCK_STREAM, 0)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Close(fd) })
	if err := syscall.Bind(fd, &syscall.SockaddrInet4{Addr: [4]byte{127, 0, 0, 1}}); err != nil {
		t.Fatal(err)
	}
	sa, err := syscall.Getsockname(fd)
	if err != nil {
		t.Fatal(err)
	}
	return sa.(*syscall.SockaddrInet4).Port
}
