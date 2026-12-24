//go:build !unix

package check

import (
	"net"
	"testing"
)

// closedPort: unix dışında dinle-kapat yöntemi (yarışlı olabilir, bkz. unix sürümü).
func closedPort(t *testing.T) int {
	t.Helper()
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := l.Addr().(*net.TCPAddr).Port
	l.Close()
	return port
}
