package probe

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestLeaderDelay(t *testing.T) {
	up := []MeshPeer{{ID: 1, Fallback: true}, {ID: 2, Fallback: false}, {ID: 5, Fallback: true}}
	cases := []struct {
		self     int64
		fallback bool
		up       []MeshPeer
		want     time.Duration
		ok       bool
	}{
		{3, true, up, 1 * MeshLeaderStep, true}, // 1 önde (2 yedek değil)
		{0, true, up, 0, true},                  // en küçük
		{9, true, up, 2 * MeshLeaderStep, true}, // 1 ve 5 önde
		{3, false, up, 0, false},                // yedek bildirici değil
		{3, true, nil, 0, false},                // tek kalan susar
	}
	for i, c := range cases {
		d, ok := LeaderDelay(c.self, c.fallback, c.up)
		if d != c.want || ok != c.ok {
			t.Errorf("%d: LeaderDelay = %v,%v; beklenen %v,%v", i, d, ok, c.want, c.ok)
		}
	}
}

// simNode sahte saatli, ağsız bir ajan: işaretler simNet üzerinden bileşene yayılır.
type simNode struct {
	id       int64
	fallback bool
	leader   MeshLeader
}

type simNet struct {
	t     *testing.T
	now   time.Time
	nodes map[int64]*simNode
	comp  map[int64]int // düğüm -> bileşen no
	hook  string
	mu    sync.Mutex
	sent  []int64
}

func newSimNet(t *testing.T, hook string, comps ...[]int64) *simNet {
	n := &simNet{t: t, now: time.Unix(1_800_000_000, 0), nodes: map[int64]*simNode{}, comp: map[int64]int{}, hook: hook}
	for ci, c := range comps {
		for _, id := range c {
			nd := &simNode{id: id, fallback: true}
			nd.leader.Now = func() time.Time { return n.now }
			n.nodes[id] = nd
			n.comp[id] = ci
		}
	}
	return n
}

func (n *simNet) peers() []MeshPeer {
	var out []MeshPeer
	for id, nd := range n.nodes {
		out = append(out, MeshPeer{ID: id, Name: "p" + string(rune('0'+id)), Fallback: nd.fallback})
	}
	return out
}

// up düğümün bileşenindeki diğer eşler.
func (n *simNet) up(id int64) []MeshPeer {
	var out []MeshPeer
	for _, p := range n.peers() {
		if p.ID != id && n.comp[p.ID] == n.comp[id] {
			out = append(out, p)
		}
	}
	return out
}

// deliver işareti from'un bileşenindeki diğer düğümlere yayar (aktarma dahil).
func (n *simNet) deliver(from int64, payload []byte) {
	for id, nd := range n.nodes {
		if id != from && n.comp[id] == n.comp[from] {
			nd.leader.Seen(payload, n.peers())
		}
	}
}

// run Main kapalıyken dur süre boyunca saniyede bir tüm düğümleri tikler.
func (n *simNet) run(dur time.Duration, mainDown bool) {
	chans := []MeshChannel{{ID: 1, Type: "webhook", Config: json.RawMessage(`{"url":"` + n.hook + `"}`), Lang: "tr"}}
	for s := time.Duration(0); s < dur; s += time.Second {
		for id := int64(1); id <= int64(len(n.nodes)); id++ {
			nd := n.nodes[id]
			var ch []MeshChannel
			if nd.fallback {
				ch = chans
			}
			if !nd.leader.Step(mainDown, len(ch) > 0, id, n.up(id)) {
				continue
			}
			n.deliver(id, nd.leader.MarkSent(id))
			var links []MeshLinkReport
			for _, p := range n.peers() {
				if p.ID == id {
					continue
				}
				st := "down"
				if n.comp[p.ID] == n.comp[id] {
					st = "up"
				}
				links = append(links, MeshLinkReport{Peer: p.ID, State: st})
			}
			var others []MeshPeer
			for _, p := range n.peers() {
				if p.ID != id {
					others = append(others, p)
				}
			}
			rep := MeshFallbackReport(id, "p"+string(rune('0'+id)), "Main", others, links, nil)
			if k, err := SendMeshFallback(context.Background(), ch, rep, n.now); err != nil || k != 1 {
				n.t.Fatalf("gönderim: %d %v", k, err)
			}
			n.mu.Lock()
			n.sent = append(n.sent, id)
			n.mu.Unlock()
		}
		n.now = n.now.Add(time.Second)
	}
}

func webhookSink(t *testing.T) (*httptest.Server, *[]string, *sync.Mutex) {
	var mu sync.Mutex
	var bodies []string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		bodies = append(bodies, string(b))
		mu.Unlock()
	}))
	t.Cleanup(srv.Close)
	return srv, &bodies, &mu
}

func TestMeshLeaderSingleNotification(t *testing.T) {
	srv, bodies, mu := webhookSink(t)
	n := newSimNet(t, srv.URL, []int64{1, 2, 3})
	n.nodes[1].fallback = false // 1 yedek değil: 2 önce
	n.run(2*time.Minute, true)
	if len(n.sent) != 1 || n.sent[0] != 2 {
		t.Fatalf("gönderenler = %v; beklenen [2]", n.sent)
	}
	mu.Lock()
	if len(*bodies) != 1 || !strings.Contains((*bodies)[0], "p2") {
		t.Fatalf("webhook gövdeleri = %q", *bodies)
	}
	mu.Unlock()

	// Main döner: yeni bildirim yok; yeniden düşünce yeni kesinti bir kez bildirilir.
	n.run(10*time.Second, false)
	n.now = n.now.Add(5 * time.Minute)
	n.run(2*time.Minute, true)
	if len(n.sent) != 2 {
		t.Fatalf("ikinci kesinti gönderenler = %v", n.sent)
	}
}

func TestMeshLeaderPartition(t *testing.T) {
	srv, bodies, mu := webhookSink(t)
	// {1,2} ve {3,4} birbirini görmüyor: bileşen başına bir; {5} tek kalan susar.
	n := newSimNet(t, srv.URL, []int64{1, 2}, []int64{3, 4}, []int64{5})
	n.run(2*time.Minute, true)
	if len(n.sent) != 2 || n.sent[0] != 1 || n.sent[1] != 3 {
		t.Fatalf("gönderenler = %v; beklenen [1 3]", n.sent)
	}
	mu.Lock()
	defer mu.Unlock()
	if len(*bodies) != 2 {
		t.Fatalf("webhook çağrısı = %d", len(*bodies))
	}
}

// TestMeshLeaderMarkBeforeOutage işareti kendi Main kaybını fark etmeden kısa
// süre önce gören ajan (kalp atışı gecikmesi) göndermez.
func TestMeshLeaderMarkBeforeOutage(t *testing.T) {
	now := time.Unix(1_800_000_000, 0)
	l := MeshLeader{Now: func() time.Time { return now }}
	l.Step(false, true, 2, nil)
	l.Seen(encodeMeshSent(1, now), []MeshPeer{{ID: 1, Fallback: true}})
	now = now.Add(10 * time.Second)
	for i := 0; i < 60; i++ {
		if l.Step(true, true, 2, []MeshPeer{{ID: 3, Fallback: true}}) {
			t.Fatal("işaret görülmüşken gönderildi")
		}
		now = now.Add(time.Second)
	}
}

// TestMeshLeaderSeenRejects yedek bildirici olmayan ya da bilinmeyen eşin
// işareti ve eski/ileri damgalı işaret bildirimi bastırmaz (GUV2-O7).
func TestMeshLeaderSeenRejects(t *testing.T) {
	peers := []MeshPeer{{ID: 1, Fallback: true}, {ID: 3, Fallback: false}}
	for _, c := range []struct {
		name    string
		payload func(now time.Time) []byte
	}{
		{"yedek olmayan eş", func(now time.Time) []byte { return encodeMeshSent(3, now) }},
		{"bilinmeyen eş", func(now time.Time) []byte { return encodeMeshSent(9, now) }},
		{"eski damga", func(now time.Time) []byte { return encodeMeshSent(1, now.Add(-2*meshSentWindow)) }},
		{"ileri damga", func(now time.Time) []byte { return encodeMeshSent(1, now.Add(2*meshSentWindow)) }},
		{"kısa yük", func(time.Time) []byte { return []byte{1, 2, 3} }},
	} {
		t.Run(c.name, func(t *testing.T) {
			now := time.Unix(1_800_000_000, 0)
			l := MeshLeader{Now: func() time.Time { return now }}
			if l.Seen(c.payload(now), peers) {
				t.Fatal("işaret aktarılacak diye kabul edildi")
			}
			sent := false
			for i := 0; i < 60; i++ {
				if l.Step(true, true, 2, []MeshPeer{{ID: 3}}) {
					sent = true
					break
				}
				now = now.Add(time.Second)
			}
			if !sent {
				t.Fatal("geçersiz işaret bildirimi bastırdı")
			}
		})
	}
	// Geçerli işaret (yedek eş, taze damga) bastırır.
	now := time.Unix(1_800_000_000, 0)
	l := MeshLeader{Now: func() time.Time { return now }}
	if !l.Seen(encodeMeshSent(1, now), peers) {
		t.Fatal("geçerli işaret kabul edilmedi")
	}
	if l.Step(true, true, 2, nil) {
		t.Fatal("geçerli işarete rağmen gönderildi")
	}
}

// TestMeshBroadcastSent işaret gerçek mesh TCP üzerinden eşe ulaşır.
func TestMeshBroadcastSent(t *testing.T) {
	key, _ := meshTestKey(t)
	got := make(chan []byte, 1)
	mk := func(id int64, on func(int64, []byte)) *Mesh {
		m := NewMesh(MeshConfig{SelfID: id, ListenAddr: "127.0.0.1:0", PingInterval: testMeshPing, LossThreshold: 3, OnSent: on})
		if err := m.Start(context.Background()); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(m.Close)
		return m
	}
	a := mk(1, nil)
	b := mk(2, func(from int64, p []byte) {
		if from == 1 {
			got <- p
		}
	})
	a.SetPeers(true, []MeshPeer{{ID: 2, Addr: meshAddr(b), Key: key}})
	b.SetPeers(true, []MeshPeer{{ID: 1, Addr: meshAddr(a), Key: key, Fallback: true}})
	waitUp(t, a, 2)
	if ps := b.Peers(); len(ps) != 1 || !ps[0].Fallback {
		t.Fatalf("Peers = %+v", ps)
	}
	want := encodeMeshSent(1, time.Unix(1_800_000_000, 0))
	if n := a.BroadcastSent(want, 0); n != 1 {
		t.Fatalf("BroadcastSent = %d", n)
	}
	select {
	case p := <-got:
		if string(p) != string(want) {
			t.Fatalf("yük = %x", p)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("işaret ulaşmadı")
	}
}
