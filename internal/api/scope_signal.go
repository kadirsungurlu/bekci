package api

import "sync"

// scopeSignal görünürlük değişikliğini açık canlı akışlara duyurur: her
// değişiklikte o ana dek dağıtılan kanal kapanır ve yenisi açılır. Akışlar
// kapanan kanalı görünce erişimi ve kapsamı hemen yeniden değerlendirir
// (aksi halde düzenli denetime, varsayılan 25 sn, kalırdı).
type scopeSignal struct {
	mu sync.Mutex
	ch chan struct{}
}

func (g *scopeSignal) wait() <-chan struct{} {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch == nil {
		g.ch = make(chan struct{})
	}
	return g.ch
}

func (g *scopeSignal) fire() {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.ch != nil {
		close(g.ch)
	}
	g.ch = make(chan struct{})
}

// ScopeChanged kullanıcı görünürlüğünü etkileyen bir yazmadan sonra çağrılır
// (kullanıcı rolü/seçimi, izleyici etiketleri, Pro müşteri kapsamı): açık SSE
// akışları kullanıcıyı yeniden yükler ve yeni kapsama göre süzer.
func (s *Server) ScopeChanged() { s.scopeSig.fire() }
