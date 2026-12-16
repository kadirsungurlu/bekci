//go:build !linux

package trace

import (
	"context"
	"net"
)

func probe(ctx context.Context, addr net.IP, port, ttl int) (Hop, error) {
	return Hop{}, ErrUnsupported
}
