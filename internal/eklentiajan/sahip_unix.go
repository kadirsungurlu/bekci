//go:build unix

package eklentiajan

import (
	"io/fs"
	"syscall"
)

// beklenenSahipUID yapılandırma dosyasının beklenen sahibi: üretimde hep 0 (root).
// Yalnız testler değiştirir (root olmayan CI kullanıcısı).
var beklenenSahipUID uint32 = 0

func ownedByRoot(st fs.FileInfo) bool {
	s, ok := st.Sys().(*syscall.Stat_t)
	return ok && s.Uid == beklenenSahipUID
}
