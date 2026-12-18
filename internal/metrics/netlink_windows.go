package metrics

import (
	"unsafe"

	"golang.org/x/sys/windows"
)

var _ linkSource = (*systemSource)(nil)

// links Windows'ta arayüz bağlantı durumları (ÜRÜN-130w): GetIfTable2Ex
// (istatistiksiz), süzme ve eşleme winLinks'te.
func (s *systemSource) links() ([]NetLink, error) {
	var t *windows.MibIfTable2
	if err := windows.GetIfTable2Ex(windows.MibIfTableNormalWithoutStatistics, &t); err != nil {
		return nil, err
	}
	defer windows.FreeMibTable(unsafe.Pointer(t))
	all := unsafe.Slice(&t.Table[0], t.NumEntries)
	rows := make([]winIfRow, 0, len(all))
	for i := range all {
		r := &all[i]
		rows = append(rows, winIfRow{
			Alias: windows.UTF16ToString(r.Alias[:]), Type: r.Type, Flags: r.InterfaceAndOperStatusFlags,
			Admin: r.AdminStatus, Oper: r.OperStatus, Media: r.MediaConnectState, SpeedBits: r.ReceiveLinkSpeed,
		})
	}
	return winLinks(rows), nil
}
