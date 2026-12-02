//go:build unix

package eklentiajan

import (
	"os"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/denetim"
)

// sahipTestte test sürecinin uid'ini beklenen sahip yapar (CI root değil);
// üretimdeki root denetimi değişmez, değer test sonunda geri alınır.
func sahipTestte(t *testing.T) {
	t.Helper()
	eski := beklenenSahipUID
	beklenenSahipUID = uint32(os.Geteuid())
	t.Cleanup(func() { beklenenSahipUID = eski })
}

func init() {
	// yerleşik denetim kimlik.d sahibi de test kullanıcısı olsun (paket testi sürecinde)
	denetim.SahipTestIcin(uint32(os.Geteuid()))
}
