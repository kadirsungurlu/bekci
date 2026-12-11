package probe

import (
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/mesh"
	"github.com/kadirsungurlu/bekci/internal/notify/kanal"
)

// Mesh-2 lider seçimi (445). Main ayaktayken bildirimi her zaman Main gönderir.
// Main'e ulaşamayan ajanlarda:
//   - bileşeninde (mesh bağlantısı up olan eşler) kimse yoksa susar (tek kalan);
//   - yedek bildirici değilse (yedek kanal almadıysa) susar;
//   - yoksa bileşendeki yedek bildiriciler arasında en küçük id önce olmak üzere
//     sırası x MeshLeaderStep bekler; bu sürede "gönderdim" işareti (meshSent)
//     gördüyse göndermez, görmediyse yedek kanallardan bir kez gönderir ve
//     işareti bağlı eşlerine yayar. İşareti alan eş de bir kez aktarır.
// Bölünmede her bileşen bir kez bildirir (bilinçli: biri diğerini göremez).

// MeshLeaderStep yedek bildiriciler arası bekleme aralığı.
const MeshLeaderStep = 15 * time.Second

// meshSentWindow kesinti başlangıcından bu kadar önce görülen işaret de sayılır
// (eşler Main kaybını bir iki kalp atışı farkla fark eder).
const meshSentWindow = time.Minute

// LeaderDelay ajanın gönderim için beklemesi gereken süre; ok=false susmalı.
// up: bu ajanla mesh bağlantısı up olan eşler (bileşen).
func LeaderDelay(self int64, selfFallback bool, up []MeshPeer) (time.Duration, bool) {
	if !selfFallback || len(up) == 0 {
		return 0, false
	}
	rank := 0
	for _, p := range up {
		if p.Fallback && p.ID < self {
			rank++
		}
	}
	return time.Duration(rank) * MeshLeaderStep, true
}

// MeshLeader bir ajanın kesinti başına gönderim kararını tutar (saat enjekte edilir).
type MeshLeader struct {
	Now func() time.Time

	mu      sync.Mutex
	start   time.Time // Main kaybının fark edildiği an; sıfır: Main ayakta
	sent    bool      // bu kesintide gönderdi ya da göndermesine gerek kalmadı
	seenAt  time.Time // son "gönderdim" işareti
	relayed time.Time // son aktarılan işaretin zamanı (bir kez aktar)
}

func (l *MeshLeader) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// Seen eşten gelen "gönderdim" işaretini kaydeder; işaret bu ajan için yeniyse
// (daha önce aktarılmadıysa) true döner: çağıran diğer eşlerine aktarır.
// peers bu ajanın bildiği eşler: işaretin sahibi bunlardan yedek bildirici
// (Fallback) olan biri değilse ya da yükteki zaman şimdiden meshSentWindow
// kadar uzaksa (eski/ileri damga, tekrar oynatma) işaret atılır; yedek kanalı
// olmayan bir eş sahte işaretle bildirimi bastıramaz (GUV2-O7).
func (l *MeshLeader) Seen(payload []byte, peers []MeshPeer) bool {
	owner, at, err := decodeMeshSentOwner(payload)
	if err != nil {
		return false
	}
	ok := false
	for _, p := range peers {
		if p.ID == owner && p.Fallback {
			ok = true
			break
		}
	}
	if !ok {
		return false
	}
	now := l.now()
	if d := now.Sub(at); d > meshSentWindow || d < -meshSentWindow {
		return false
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	l.seenAt = now
	if !at.After(l.relayed) {
		return false
	}
	l.relayed = at
	return true
}

// Step bir tik: mainDown Main'e ulaşılamıyor mu, selfFallback ajan yedek
// bildirici mi (yedek kanalı var mı), up bileşendeki eşler. true: şimdi gönder
// (aynı kesintide bir daha true dönmez).
func (l *MeshLeader) Step(mainDown, selfFallback bool, self int64, up []MeshPeer) bool {
	now := l.now()
	l.mu.Lock()
	defer l.mu.Unlock()
	if !mainDown {
		l.start, l.sent = time.Time{}, false
		return false
	}
	if l.start.IsZero() {
		l.start = now
	}
	if l.sent {
		return false
	}
	if !l.seenAt.IsZero() && !l.seenAt.Before(l.start.Add(-meshSentWindow)) {
		l.sent = true // başka bir eş bildirdi
		return false
	}
	d, ok := LeaderDelay(self, selfFallback, up)
	if !ok || now.Sub(l.start) < d {
		return false
	}
	l.sent = true
	return true
}

// MarkSent kendi gönderiminin işaret yükü: gönderen id + zaman (aktarımda kimlik).
func (l *MeshLeader) MarkSent(self int64) []byte {
	now := l.now()
	l.mu.Lock()
	l.relayed = now
	l.mu.Unlock()
	return encodeMeshSent(self, now)
}

func encodeMeshSent(owner int64, at time.Time) []byte {
	b := make([]byte, 16)
	binary.BigEndian.PutUint64(b, uint64(owner))
	binary.BigEndian.PutUint64(b[8:], uint64(at.UnixNano()))
	return b
}

func decodeMeshSentOwner(b []byte) (int64, time.Time, error) {
	if len(b) < 16 {
		return 0, time.Time{}, errors.New("mesh: gönderdim yükü eksik")
	}
	return int64(binary.BigEndian.Uint64(b)), time.Unix(0, int64(binary.BigEndian.Uint64(b[8:]))), nil
}

// MeshFallbackReport ajanın kendi gözünden mesh raporu: düğümler Main + ajan +
// eşler; kenarlar ajandan eşlere ölçülen durum, ajan -> Main kopuk ve eşlerin
// ping yüküyle bildirdiği görünümler (views, nil olabilir; viewEdges).
func MeshFallbackReport(self int64, selfName, mainName string, peers []MeshPeer, links []MeshLinkReport, views map[int64]MeshPeerView) mesh.Report {
	names := mesh.Names{mesh.MainID: mainName, self: selfName}
	nodes := []int64{mesh.MainID, self}
	edges := []mesh.Edge{{Src: self, Dst: mesh.MainID, State: mesh.StateDown}}
	state := map[int64]string{}
	for _, l := range links {
		state[l.Peer] = l.State
	}
	for _, p := range peers {
		names[p.ID] = p.Name
		nodes = append(nodes, p.ID)
		st := state[p.ID]
		if st == "" {
			st = mesh.StateUnknown
		}
		edges = append(edges, mesh.Edge{Src: self, Dst: p.ID, State: st})
	}
	edges = append(edges, viewEdges(self, views)...)
	return mesh.Report{Verdict: mesh.Evaluate(nodes, edges), Names: names, Owner: self}
}

// SendMeshFallback raporu yedek kanalların her birine gönderir. n başarılı
// kanal sayısı; err başarısız kanalları listeler (n > 0 iken de dolu olabilir).
func SendMeshFallback(ctx context.Context, chans []MeshChannel, r mesh.Report, at time.Time) (int, error) {
	ok := 0
	var errs []error
	for _, ch := range chans {
		p, found := kanal.Get(ch.Type)
		if !found {
			errs = append(errs, fmt.Errorf("kanal %d: bilinmeyen tür %q", ch.ID, ch.Type))
			continue
		}
		rep := r
		ev := kanal.Event{Kind: kanal.KindMesh, Time: at, Mesh: &rep, Lang: ch.Lang, MeshProbes: r.Probes()}
		if err := p.Send(ctx, ch.Config, ev); err != nil {
			errs = append(errs, fmt.Errorf("kanal %d (%s): %w", ch.ID, ch.Type, err))
			continue
		}
		ok++
	}
	if ok == 0 && len(errs) == 0 {
		return 0, errors.New("mesh: yedek kanal yok")
	}
	if ok == 0 {
		return 0, errors.Join(errs...)
	}
	return ok, errors.Join(errs...)
}
