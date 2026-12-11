// Package netguard, izleyici ve bildirim hedeflerinin bağlanacağı adresi
// bağlantı anında denetler (net.Dialer.Control). Denetim ad çözümünden sonra,
// gerçekten bağlanılan IP üzerinde yapıldığı için yönlendirme ve DNS yeniden
// bağlama (rebinding) ile aşılamaz.
//
// Varsayılan: bağlantı yerel (link-local) adresler ve bulut metadata uçları
// engelli; ALLOW_LINK_LOCAL=1 açar. BLOCK_PRIVATE_TARGETS=1 ile ayrıca
// loopback, özel ağlar (RFC 1918, ULA, CGNAT) ve belirtilmemiş adres engellenir.
package netguard

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/netip"
	"os"
	"sync/atomic"
	"syscall"
)

// ErrBlocked, hedef adres politika gereği engellendiğinde döner.
var ErrBlocked = errors.New("target address blocked")

// Policy hangi adres sınıflarının engelleneceğini söyler.
type Policy struct {
	AllowLinkLocal bool // 169.254/16, fe80::/10, metadata uçları
	BlockPrivate   bool // loopback, RFC 1918, fc00::/7, 100.64/10, 0.0.0.0, ::
}

var current atomic.Pointer[Policy]

func init() { current.Store(ptr(FromEnv())) }

func ptr(p Policy) *Policy { return &p }

// FromEnv ortam değişkenlerinden politikayı okur.
func FromEnv() Policy {
	return Policy{
		AllowLinkLocal: os.Getenv("ALLOW_LINK_LOCAL") == "1",
		BlockPrivate:   os.Getenv("BLOCK_PRIVATE_TARGETS") == "1",
	}
}

// Current etkin politikayı döner.
func Current() Policy { return *current.Load() }

// Set etkin politikayı değiştirir ve öncekini döner (testler için).
func Set(p Policy) Policy { return *current.Swap(&p) }

var (
	cgnat    = netip.MustParsePrefix("100.64.0.0/10")
	awsMeta6 = netip.MustParseAddr("fd00:ec2::254")
)

// Blocked, ip'nin etkin politikayla engellenip engellenmediğini söyler.
func Blocked(ip netip.Addr) bool { return Current().Blocked(ip) }

// Blocked, ip'nin bu politikayla engellenip engellenmediğini söyler.
func (p Policy) Blocked(ip netip.Addr) bool {
	ip = ip.Unmap()
	if !ip.IsValid() {
		return true
	}
	if !p.AllowLinkLocal && (ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip == awsMeta6) {
		return true
	}
	if p.BlockPrivate && (ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() || cgnat.Contains(ip)) {
		return true
	}
	return false
}

// Control, net.Dialer.Control olarak kullanılır: bağlanılacak IP engelliyse
// bağlantı kurulmadan hata döner.
func Control(network, address string, _ syscall.RawConn) error {
	host, _, err := net.SplitHostPort(address)
	if err != nil {
		host = address
	}
	ip, err := netip.ParseAddr(host)
	if err != nil {
		// Unix soketi vb.: IP değil, denetim dışı.
		return nil
	}
	if Blocked(ip) {
		return fmt.Errorf("%w: %s", ErrBlocked, ip)
	}
	return nil
}

// Dialer, Control'u takılı yeni bir net.Dialer döner.
func Dialer(base net.Dialer) *net.Dialer {
	if prev := base.Control; prev != nil {
		base.Control = func(network, address string, c syscall.RawConn) error {
			if err := Control(network, address, c); err != nil {
				return err
			}
			return prev(network, address, c)
		}
	} else {
		base.Control = Control
	}
	return &base
}

// DialContext, engel denetimli bağlantı açar.
func DialContext(ctx context.Context, network, address string) (net.Conn, error) {
	return Dialer(net.Dialer{}).DialContext(ctx, network, address)
}

// CheckHost, host'u çözer ve adreslerinden biri engelliyse hata döner.
// Bağlantı kancası olmayan istemciler (ör. websocket üzerinden MQTT) için
// bağlantıdan önce yapılan denetimdir; DNS yeniden bağlamaya karşı
// Control kadar sağlam değildir.
func CheckHost(ctx context.Context, host string) error {
	if ip, err := netip.ParseAddr(host); err == nil {
		if Blocked(ip) {
			return fmt.Errorf("%w: %s", ErrBlocked, ip)
		}
		return nil
	}
	ips, err := net.DefaultResolver.LookupNetIP(ctx, "ip", host)
	if err != nil {
		return err
	}
	for _, ip := range ips {
		if Blocked(ip) {
			return fmt.Errorf("%w: %s", ErrBlocked, ip)
		}
	}
	return nil
}

// Internal, ip'nin iç ağ adresi (loopback, özel ağ, CGNAT, belirtilmemiş,
// bağlantı yerel) olup olmadığını söyler; politika ne olursa olsun.
func Internal(ip netip.Addr) bool {
	ip = ip.Unmap()
	return !ip.IsValid() || ip.IsLoopback() || ip.IsPrivate() || ip.IsUnspecified() ||
		cgnat.Contains(ip) || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || ip == awsMeta6
}
