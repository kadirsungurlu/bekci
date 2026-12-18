//go:build linux || windows

package metrics

import (
	"context"
	"os"
)

var _ upsSource = (*systemSource)(nil)

// ups yerel NUT ve apcupsd sunucularından UPS durumu (ÜRÜN-139).
func (s *systemSource) ups(ctx context.Context) ([]UPS, error) {
	nut, apc := upsAddrs(os.Getenv)
	return queryUPS(ctx, nut, apc)
}
