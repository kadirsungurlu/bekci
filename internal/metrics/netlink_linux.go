package metrics

import "path/filepath"

var _ linkSource = (*systemSource)(nil)

// links host'un fiziksel arayüzlerinin bağlantı durumu ve hızı (ÜRÜN-130;
// Docker ajanında HOST_SYS host sysfs'i olmalı). Köprü, VLAN, bond üyesi ve
// sanal arayüzler netKeeper ile ayıklanır.
func (s *systemSource) links() ([]NetLink, error) {
	return readLinks(filepath.Join(s.sys, "class", "net"), netKeeper(s.sys, filepath.Join(s.proc, "1")))
}
