//go:build !linux

package check

import "net"

func udpRecvErr(net.Conn) {}
