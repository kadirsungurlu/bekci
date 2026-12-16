//go:build linux

package trace

import (
	"context"
	"encoding/binary"
	"errors"
	"net"
	"time"

	"golang.org/x/sys/unix"
)

// ICMP "hedefe ulaşılamaz" türü (IPv4 / IPv6); süre aşıldı ara atlamadır.
const (
	icmpUnreach  = 3
	icmp6Unreach = 1
)

// probe TTL'i ttl olan tek bir bağlantı denemesi yapar.
func probe(ctx context.Context, addr net.IP, port, ttl int) (Hop, error) {
	var h Hop
	v4 := addr.To4() != nil
	family, level, optTTL, optErr := unix.AF_INET, unix.IPPROTO_IP, unix.IP_TTL, unix.IP_RECVERR
	if !v4 {
		family, level, optTTL, optErr = unix.AF_INET6, unix.IPPROTO_IPV6, unix.IPV6_UNICAST_HOPS, unix.IPV6_RECVERR
	}
	fd, err := unix.Socket(family, unix.SOCK_STREAM|unix.SOCK_NONBLOCK|unix.SOCK_CLOEXEC, 0)
	if err != nil {
		return h, err
	}
	defer unix.Close(fd)
	if err := unix.SetsockoptInt(fd, level, optTTL, ttl); err != nil {
		return h, err
	}
	if err := unix.SetsockoptInt(fd, level, optErr, 1); err != nil {
		return h, err
	}
	var sa unix.Sockaddr
	if v4 {
		s := &unix.SockaddrInet4{Port: port}
		copy(s.Addr[:], addr.To4())
		sa = s
	} else {
		s := &unix.SockaddrInet6{Port: port}
		copy(s.Addr[:], addr.To16())
		sa = s
	}
	start := time.Now()
	err = unix.Connect(fd, sa)
	if err != nil && !errors.Is(err, unix.EINPROGRESS) {
		return h, nil
	}
	wait := HopWait
	if dl, ok := ctx.Deadline(); ok && time.Until(dl) < wait {
		wait = time.Until(dl)
	}
	deadline := start.Add(wait)
	for {
		left := time.Until(deadline)
		if left <= 0 {
			return h, nil // yanıt yok
		}
		ms := int(left / time.Millisecond)
		if ms > 200 {
			ms = 200 // bağlam iptalini sık denetle
		}
		pfd := []unix.PollFd{{Fd: int32(fd), Events: unix.POLLOUT}}
		n, perr := unix.Poll(pfd, ms)
		if ctx.Err() != nil {
			return h, nil
		}
		if perr != nil {
			if errors.Is(perr, unix.EINTR) {
				continue
			}
			return h, perr
		}
		if n == 0 {
			continue
		}
		elapsed := float64(time.Since(start).Microseconds()) / 1000
		if ip, typ, ok := readErrQueue(fd); ok {
			h.IP, h.Ms = ip, elapsed
			// Hedeften gelen "port ulaşılamaz" da varış sayılır; ara
			// yönlendiricinin reddi (yönetsel yasak vb.) ulaşılamaz.
			un := (v4 && typ == icmpUnreach) || (!v4 && typ == icmp6Unreach)
			if un && !net.ParseIP(ip).Equal(addr) {
				h.Unreachable = true
			}
			return h, nil
		}
		soErr, _ := unix.GetsockoptInt(fd, unix.SOL_SOCKET, unix.SO_ERROR)
		if soErr == 0 || soErr == int(unix.ECONNREFUSED) {
			h.IP, h.Ms, h.Reached = addr.String(), elapsed, true
			return h, nil
		}
		// Başka hata (ör. ağ ulaşılamaz): yanıt yok say.
		return h, nil
	}
}

// readErrQueue soketin hata kuyruğundan ICMP kaynağını okur.
func readErrQueue(fd int) (ip string, typ uint8, ok bool) {
	buf := make([]byte, 512)
	oob := make([]byte, 512)
	_, oobn, _, _, err := unix.Recvmsg(fd, buf, oob, unix.MSG_ERRQUEUE|unix.MSG_DONTWAIT)
	if err != nil {
		return "", 0, false
	}
	msgs, err := unix.ParseSocketControlMessage(oob[:oobn])
	if err != nil {
		return "", 0, false
	}
	for _, m := range msgs {
		isV4 := m.Header.Level == unix.IPPROTO_IP && m.Header.Type == unix.IP_RECVERR
		isV6 := m.Header.Level == unix.IPPROTO_IPV6 && m.Header.Type == unix.IPV6_RECVERR
		if !isV4 && !isV6 {
			continue
		}
		return parseExtErr(m.Data)
	}
	return "", 0, false
}

// parseExtErr struct sock_extended_err (16 bayt) + kaynak sockaddr.
func parseExtErr(d []byte) (ip string, typ uint8, ok bool) {
	const extLen = 16
	if len(d) < extLen+8 {
		return "", 0, false
	}
	origin := d[4]
	if origin != unix.SO_EE_ORIGIN_ICMP && origin != unix.SO_EE_ORIGIN_ICMP6 {
		return "", 0, false
	}
	typ = d[5]
	sa := d[extLen:]
	switch binary.NativeEndian.Uint16(sa[0:2]) {
	case unix.AF_INET:
		return net.IP(sa[4:8]).String(), typ, true
	case unix.AF_INET6:
		if len(sa) < 24 {
			return "", 0, false
		}
		return net.IP(sa[8:24]).String(), typ, true
	}
	return "", 0, false
}
