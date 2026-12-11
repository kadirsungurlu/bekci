package uygulama

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/kadirsungurlu/bekci/internal/probe"
)

// meshRunner kontrol noktaları arası TCP ping'i (internal/probe/meshtcp.go)
// ajana bağlar. Mesh ilk eş listesi gelince başlatılır: sunucu ajanlarına
// panel eş listesi vermez (404), onlarda port hiç açılmaz.
type meshRunner struct {
	ctx    context.Context
	addr   string // MESH_ADDR; "" dinleme yok
	log    *slog.Logger
	mu     sync.Mutex
	mesh   *probe.Mesh
	timing probe.MeshTiming
	peers  probe.MeshPeersResponse // son eş listesi (adlar, yedek bayrakları)

	leader probe.MeshLeader // 445: Main'e ulaşılamayınca yedek kanal lideri
	obNext time.Time        // 446: başarısız outbox yüklemesinden sonra sonraki deneme (yalnız leaderTick)
	down   time.Time        // 448c: Main'e ulaşılamamaya başlanan an (yalnız leaderTick)
}

// meshClient lider döngüsünün ajandan okuduğu durum (probe.Client).
type meshClient interface {
	MainLoss() int
	MeshChannels() []probe.MeshChannel
	QueueMeshOutbox(probe.MeshOutboxItem)
	MeshOutboxLen() int
	FlushMeshOutbox(context.Context) error
}

func newMeshRunner(ctx context.Context, addr string, log *slog.Logger) *meshRunner {
	if addr == "-" {
		addr = ""
	}
	return &meshRunner{ctx: ctx, addr: addr, log: log,
		timing: probe.MeshTiming{MeshEnabled: true, PingSec: 5, LossThreshold: 3, PanelSec: 5}}
}

func (r *meshRunner) cur() *probe.Mesh {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.mesh
}

// Report / ListenPort: probe.MeshSource.
func (r *meshRunner) Report() []probe.MeshLinkReport {
	if m := r.cur(); m != nil {
		return m.Report()
	}
	return nil
}

func (r *meshRunner) ListenPort() int {
	if m := r.cur(); m != nil {
		return m.ListenPort()
	}
	return 0
}

func (r *meshRunner) onTiming(t probe.MeshTiming) {
	r.mu.Lock()
	r.timing = t
	m := r.mesh
	r.mu.Unlock()
	if m != nil && t.PingSec > 0 && t.LossThreshold > 0 {
		m.SetTiming(time.Duration(t.PingSec)*time.Second, t.LossThreshold)
	}
}

func (r *meshRunner) onPeers(p probe.MeshPeersResponse) {
	r.mu.Lock()
	if r.mesh == nil {
		if len(p.Peers) == 0 || p.Self == 0 {
			r.mu.Unlock()
			return
		}
		t := r.timing
		m := probe.NewMesh(probe.MeshConfig{SelfID: p.Self, ListenAddr: r.addr,
			PingInterval: time.Duration(max(t.PingSec, 1)) * time.Second, LossThreshold: max(t.LossThreshold, 1),
			OnSent: r.onSent,
			Logf:   func(f string, a ...any) { r.log.Debug("mesh", "msg", fmt.Sprintf(f, a...)) }})
		if err := m.Start(r.ctx); err != nil {
			// Port açılamadıysa yalnız giden bağlantılarla ölçülür.
			r.log.Warn("mesh dinleyicisi açılamadı; yalnız giden bağlantı", "addr", r.addr, "err", err)
			m = probe.NewMesh(probe.MeshConfig{SelfID: p.Self, PingInterval: time.Duration(max(t.PingSec, 1)) * time.Second,
				LossThreshold: max(t.LossThreshold, 1), OnSent: r.onSent})
			if err := m.Start(r.ctx); err != nil {
				r.mu.Unlock()
				r.log.Warn("mesh başlatılamadı", "err", err)
				return
			}
		}
		r.mesh = m
		go func() { <-r.ctx.Done(); m.Close() }()
	}
	m := r.mesh
	r.peers = p
	r.mu.Unlock()
	m.SetPeers(m.ListenPort() > 0, p.Peers)
}

// onSent eşten "gönderdim" işareti: kaydet, yeniyse diğer eşlere bir kez aktar.
func (r *meshRunner) onSent(from int64, payload []byte) {
	m := r.cur()
	if m == nil {
		return
	}
	if r.leader.Seen(payload, m.Peers()) {
		m.BroadcastSent(payload, from)
	}
}

// leaderLoop saniyede bir lider kararını verir; Main'e ulaşılamıyorsa ve sıra
// bu ajandaysa yedek kanallardan bir kez bildirir ve işareti yayar.
func (r *meshRunner) leaderLoop(c meshClient) {
	t := time.NewTicker(time.Second)
	defer t.Stop()
	for {
		select {
		case <-r.ctx.Done():
			return
		case <-t.C:
		}
		r.leaderTick(c)
	}
}

func (r *meshRunner) leaderTick(c meshClient) {
	r.mu.Lock()
	m, peers, timing := r.mesh, r.peers, r.timing
	r.mu.Unlock()
	if m == nil || !timing.MeshEnabled {
		return
	}
	links := m.Report()
	up := map[int64]bool{}
	for _, l := range links {
		up[l.Peer] = l.State == "up"
	}
	var comp []probe.MeshPeer
	for _, p := range m.Peers() {
		if up[p.ID] {
			comp = append(comp, p)
		}
	}
	chans := c.MeshChannels()
	mainDown := c.MainLoss() >= max(timing.LossThreshold, 1)
	if mainDown {
		m.SetMainState("down")
	} else {
		m.SetMainState("up")
	}
	if !mainDown && c.MeshOutboxLen() > 0 && !time.Now().Before(r.obNext) {
		// Main döndü: yedek kanaldan gidenleri yükle (Main tekrar bildirmez).
		fctx, cancel := context.WithTimeout(r.ctx, 15*time.Second)
		if err := c.FlushMeshOutbox(fctx); err != nil {
			r.obNext = time.Now().Add(30 * time.Second)
			r.log.Warn("mesh: outbox yüklenemedi", "err", err)
		}
		cancel()
	}
	views := m.PeerViews()
	if !mainDown {
		r.down = time.Time{}
	} else if r.down.IsZero() {
		r.down = time.Now()
	}
	// 448c: eşlerden biri hâlâ "Main up" diyorsa (kalp atışı eşiği geriden
	// geliyor) en çok 2 panel + 2 ping aralığı bekle; rapor çelişkisiz olsun.
	grace := time.Duration(2*max(timing.PanelSec, 1)+2*max(timing.PingSec, 1)) * time.Second
	if mainDown && !probe.MainViewsAgree(views) && time.Since(r.down) < grace {
		return
	}
	if !r.leader.Step(mainDown, len(chans) > 0, peers.Self, comp) {
		return
	}
	mark := r.leader.MarkSent(peers.Self)
	m.BroadcastSent(mark, 0)
	rep := probe.MeshFallbackReport(peers.Self, peers.SelfName, peers.MainName, m.Peers(), links, views)
	ctx, cancel := context.WithTimeout(r.ctx, 30*time.Second)
	defer cancel()
	at := time.Now()
	n, err := probe.SendMeshFallback(ctx, chans, rep, at)
	if n > 0 {
		c.QueueMeshOutbox(probe.MeshOutboxItem{SentAt: at.Unix(), Channels: n, Report: rep})
	}
	if err != nil {
		r.log.Warn("mesh: yedek kanal bildirimi", "basarili", n, "err", err)
	} else {
		r.log.Info("mesh: Main'e ulaşılamıyor, yedek kanaldan bildirildi", "kanal", n)
	}
}
