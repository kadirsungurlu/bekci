package probe

import (
	"encoding/binary"
	"errors"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
)

// Eş görünümü (448c): her ajan ping yükünde kendi gördüğü bağları (eş -> durum)
// ve Main'e ulaşıp ulaşamadığını taşır. Main'e ulaşamayan lider yedek kanal
// raporunu yalnız kendi ölçümleriyle değil, eşlerin gördükleriyle de yorumlar;
// böylece [A,B] | [Main,C] bölünmesi "yetersiz gözlem" yerine bölünme çıkar.
// Eski ajan ping yükünü yok sayar, boş yüklü ping'i yeni ajan yok sayar.
//
// Yük biçimi: sürüm uint8 (1) | main durumu uint8 | adet uint16 |
// adet x (eş id int64 + durum uint8). Durum: 0 bilinmiyor, 1 up, 2 down.

const (
	meshViewVersion = 1
	// meshViewMax yükteki en çok eş (çerçeve 4 KB sınırının altında kalır).
	meshViewMax = 300
	// meshViewKeep bağlantısı kopan eşin son görünümünün saklandığı süre.
	meshViewKeep = 10 * time.Minute
)

var errMeshView = errors.New("mesh: eş görünümü bozuk")

// MeshPeerView bir eşin ping yüküyle bildirdiği son görünüm.
type MeshPeerView struct {
	Main  string           // eşin Main'e ulaşımı: up | down | unknown
	Links []MeshLinkReport // yalnız Peer + State dolu
	At    time.Time        // alındığı an
	Fresh bool             // eşe bağlantı şu an açık ve görünüm taze
}

func viewStateByte(s string) byte {
	switch s {
	case mesh.StateUp:
		return 1
	case mesh.StateDown:
		return 2
	}
	return 0
}

func viewStateString(b byte) string {
	switch b {
	case 1:
		return mesh.StateUp
	case 2:
		return mesh.StateDown
	}
	return mesh.StateUnknown
}

func encodeMeshView(main string, links []MeshLinkReport) []byte {
	if len(links) > meshViewMax {
		links = links[:meshViewMax]
	}
	b := make([]byte, 4, 4+len(links)*9)
	b[0], b[1] = meshViewVersion, viewStateByte(main)
	binary.BigEndian.PutUint16(b[2:], uint16(len(links)))
	for _, l := range links {
		b = binary.BigEndian.AppendUint64(b, uint64(l.Peer))
		b = append(b, viewStateByte(l.State))
	}
	return b
}

func decodeMeshView(b []byte) (string, []MeshLinkReport, error) {
	if len(b) < 4 || b[0] != meshViewVersion {
		return "", nil, errMeshView
	}
	n := int(binary.BigEndian.Uint16(b[2:]))
	if n > meshViewMax || len(b) != 4+n*9 {
		return "", nil, errMeshView
	}
	out := make([]MeshLinkReport, 0, n)
	for i := 0; i < n; i++ {
		o := 4 + i*9
		out = append(out, MeshLinkReport{Peer: int64(binary.BigEndian.Uint64(b[o:])), State: viewStateString(b[o+8])})
	}
	return viewStateString(b[1]), out, nil
}

// SetMainState ajanın Main'e ulaşımını ping yüküne koyar (up | down | unknown).
func (m *Mesh) SetMainState(s string) {
	m.mu.Lock()
	m.mainState = s
	m.mu.Unlock()
}

// viewPayload ping yükü: Main durumu + kendi bağ ölçümleri.
func (m *Mesh) viewPayload() []byte {
	m.mu.Lock()
	main := m.mainState
	m.mu.Unlock()
	return encodeMeshView(main, m.Report())
}

// recordView eşten gelen ping yükünü saklar; boş ya da bozuk yük yok sayılır.
func (m *Mesh) recordView(p *meshPeer, payload []byte) {
	if len(payload) == 0 {
		return
	}
	main, links, err := decodeMeshView(payload)
	if err != nil {
		return
	}
	m.mu.Lock()
	p.view = &MeshPeerView{Main: main, Links: links, At: m.now()}
	m.mu.Unlock()
}

// PeerViews eşlerin son görünümleri. Fresh: bağlantı açık ve görünüm
// (loss+2) ping aralığından yeni. meshViewKeep'ten eski görünüm dönmez.
func (m *Mesh) PeerViews() map[int64]MeshPeerView {
	now := m.now()
	m.mu.Lock()
	defer m.mu.Unlock()
	fresh := m.ping * time.Duration(m.loss+2)
	out := map[int64]MeshPeerView{}
	for id, p := range m.peers {
		if p.view == nil || now.Sub(p.view.At) > meshViewKeep {
			continue
		}
		v := *p.view
		v.Fresh = p.cur != nil && now.Sub(v.At) <= fresh
		out[id] = v
	}
	return out
}

// viewEdges eş görünümlerinden rapora eklenecek kenarlar. Taze görünümün tüm
// kenarları alınır. Bayat görünüm (eşe artık ulaşılamıyor) yalnız bizim
// tarafın dışında kalan düğümler arasındaki son bilinen kenarları verir: bizim
// taraftan ölçülemeyen öbür taraf (ör. C -> Main) böylece bilinir; bizimle
// arasındaki kenarlar taze ölçümümüzle çelişeceği için alınmaz.
func viewEdges(self int64, views map[int64]MeshPeerView) []mesh.Edge {
	ours := map[int64]bool{self: true}
	for id, v := range views {
		if v.Fresh {
			ours[id] = true
		}
	}
	var edges []mesh.Edge
	add := func(src, dst int64, st string, fresh bool) {
		if st != mesh.StateUp && st != mesh.StateDown {
			return
		}
		if !fresh && ours[dst] {
			return
		}
		edges = append(edges, mesh.Edge{Src: src, Dst: dst, State: st})
	}
	for id, v := range views {
		add(id, mesh.MainID, v.Main, v.Fresh)
		for _, l := range v.Links {
			if l.Peer != id {
				add(id, l.Peer, l.State, v.Fresh)
			}
		}
	}
	return edges
}

// MainViewsAgree Main'e ulaşamayan lider için: taze görünümü olan hiçbir eş
// hâlâ "Main up" demiyorsa true. Kesintide eşlerin kalp atışı eşiği birkaç
// saniye geriden gelir; lider bu kısa sürede bekler ki rapor çelişmesin.
func MainViewsAgree(views map[int64]MeshPeerView) bool {
	for _, v := range views {
		if v.Fresh && v.Main == mesh.StateUp {
			return false
		}
	}
	return true
}
