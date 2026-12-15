package check

import (
	"context"
	"net"
	"strings"
)

// IP sürümü zorlama (ÜRÜN-10): http, tcp, tlscert ve ping ayarlarında
// ip_family alanı. Boş ya da "auto" = işletim sisteminin seçimi (eski davranış),
// "4" yalnız IPv4, "6" yalnız IPv6. Kayıtta "auto" boş olarak saklanır; ajan
// aynı check paketini kullandığı için konumlarda da aynı biçimde uygulanır.

func normIPFamily(f string) (string, error) {
	switch strings.TrimSpace(strings.ToLower(f)) {
	case "", "auto":
		return "", nil
	case "4", "ipv4":
		return "4", nil
	case "6", "ipv6":
		return "6", nil
	}
	return "", invalid("IP sürümü auto, 4 ya da 6 olmalı")
}

// netFamily temel ağ adına ("tcp", "ip") sürüm ekini getirir: tcp4, ip6 ...
func netFamily(base, family string) string {
	if family == "4" || family == "6" {
		return base + family
	}
	return base
}

// familyDial http.Transport.DialContext'i seçilen sürüme bağlar ("tcp" -> "tcp4"/"tcp6").
func familyDial(dial func(ctx context.Context, network, addr string) (net.Conn, error), family string) func(ctx context.Context, network, addr string) (net.Conn, error) {
	if family == "" {
		return dial
	}
	return func(ctx context.Context, network, addr string) (net.Conn, error) {
		if network == "tcp" {
			network = netFamily("tcp", family)
		}
		return dial(ctx, network, addr)
	}
}
