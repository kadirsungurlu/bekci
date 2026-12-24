package check

import (
	"net"
	"syscall"
)

// udpRecvErr ICMP "makineye/ağa ulaşılamıyor" hatalarının da okumaya düşmesini
// sağlar: Linux bağlı UDP yuvasında varsayılan olarak yalnız "port erişilemez"i verir.
// Ayarlanamazsa eski davranış sürer.
func udpRecvErr(conn net.Conn) {
	sc, ok := conn.(syscall.Conn)
	if !ok {
		return
	}
	rc, err := sc.SyscallConn()
	if err != nil {
		return
	}
	v6 := false
	if a, ok := conn.RemoteAddr().(*net.UDPAddr); ok {
		v6 = a.IP.To4() == nil
	}
	rc.Control(func(fd uintptr) {
		if v6 {
			syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IPV6, syscall.IPV6_RECVERR, 1)
			return
		}
		syscall.SetsockoptInt(int(fd), syscall.IPPROTO_IP, syscall.IP_RECVERR, 1)
	})
}
