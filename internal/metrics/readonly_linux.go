package metrics

import (
	"os"
	"path/filepath"
)

var _ fstabSource = (*systemSource)(nil)

// fstabRW host'un fstab'ı (Docker ajanında HOST_ETC, yoksa HOST_ROOT/etc).
// Okunamazsa boş: yalnız "önce rw görüldü" kuralı geçerli olur.
func (s *systemSource) fstabRW() map[string]bool {
	p := "/etc/fstab"
	switch {
	case s.etc != "":
		p = filepath.Join(s.etc, "fstab")
	case s.root != "":
		p = filepath.Join(s.root, "etc", "fstab")
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return nil
	}
	return parseFstabRW(string(b))
}
