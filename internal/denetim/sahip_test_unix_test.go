//go:build !windows

package denetim

import (
	"os"
	"testing"
)

// sahipTestte kimlik dosyası sahibini test sürecinin uid'i yapar; test sonunda geri alınır.
func sahipTestte(t *testing.T) {
	t.Helper()
	eski := beklenenSahip
	beklenenSahip = uint32(os.Geteuid())
	t.Cleanup(func() { beklenenSahip = eski })
}
