package probe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

// chServer sahte panel: kalp atışında channels_version, kanal ucunda şifreli yük.
type chServer struct {
	mu    sync.Mutex
	chans []MeshChannel
	off   bool // ajan yedek bildirici değil: sürüm boş, uç 403
	gets  int
	srv   *httptest.Server
}

func (h *chServer) payload(token string) MeshChannelsResponse {
	r, _ := SealMeshChannels(token, 7, h.chans)
	return r
}

func newCHServer(t *testing.T) *chServer {
	h := &chServer{}
	h.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h.mu.Lock()
		defer h.mu.Unlock()
		token := strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer ")
		switch r.URL.Path {
		case "/api/probe/mesh":
			resp := MeshHeartbeatResponse{Timing: MeshTiming{PanelSec: 2}}
			if !h.off {
				resp.ChannelsVersion = h.payload(token).Version
			}
			json.NewEncoder(w).Encode(resp)
		case "/api/probe/mesh/channels":
			if h.off {
				w.WriteHeader(http.StatusForbidden)
				return
			}
			h.gets++
			json.NewEncoder(w).Encode(h.payload(token))
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(h.srv.Close)
	return h
}

func newCHClient(t *testing.T, h *chServer, dir, token string) *Client {
	t.Helper()
	// Birim saniye: kalp atışı elle çağrılır; 1 ms birimde zaman aşımı 2 ms olur, istek yavaş makinede kaçar.
	c, err := New(Config{Server: h.srv.URL, Token: token, AllowInsecure: true, Unit: time.Second, NoMetrics: true, StateDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func TestMeshChannelsState(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, meshChannelsFileName)
	h := newCHServer(t)
	secret := "https://hooks.example/gizli-adres"
	h.chans = []MeshChannel{{ID: 1, Name: "Webhook", Type: "webhook", Config: json.RawMessage(`{"url":"` + secret + `"}`)}}
	ctx := context.Background()

	c := newCHClient(t, h, dir, "upr_bir")
	c.loadMeshChannels()
	c.heartbeatOnce(ctx)
	if got := c.MeshChannels(); len(got) != 1 || got[0].Name != "Webhook" {
		t.Fatalf("kanallar: %+v", got)
	}
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Errorf("dosya izni %v, 0600 bekleniyordu", fi.Mode().Perm())
	}
	raw, _ := os.ReadFile(path)
	if strings.Contains(string(raw), secret) || strings.Contains(string(raw), "Webhook") {
		t.Fatal("dosyada düz metin var")
	}
	// Sürüm aynıyken yeniden çekilmez.
	c.heartbeatOnce(ctx)
	if h.gets != 1 {
		t.Fatalf("kanal ucu %d kez çağrıldı, 1 bekleniyordu", h.gets)
	}
	// Kanal değişince bir kalp atışında güncellenir.
	h.mu.Lock()
	h.chans = append(h.chans, MeshChannel{ID: 2, Name: "E-posta", Type: "email", Config: json.RawMessage(`{}`)})
	h.mu.Unlock()
	c.heartbeatOnce(ctx)
	if got := c.MeshChannels(); len(got) != 2 || h.gets != 2 {
		t.Fatalf("güncellenmedi: %d kanal, %d istek", len(got), h.gets)
	}

	// Yeniden başlatma: aynı belirteçle dosyadan yüklenir, panel olmadan da elde.
	c2 := newCHClient(t, h, dir, "upr_bir")
	c2.loadMeshChannels()
	if got := c2.MeshChannels(); len(got) != 2 {
		t.Fatalf("dosyadan yüklenmedi: %+v", got)
	}
	c2.heartbeatOnce(ctx)
	if h.gets != 2 {
		t.Fatalf("sürüm aynıyken yeniden çekildi: %d", h.gets)
	}

	// Belirteç yenilendi: eski dosya çözülemez ve silinir.
	c3 := newCHClient(t, h, dir, "upr_iki")
	c3.loadMeshChannels()
	if c3.MeshChannels() != nil {
		t.Fatal("yanlış belirteçle kanal yüklendi")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("eski dosya silinmedi: %v", err)
	}
	c3.heartbeatOnce(ctx)
	if len(c3.MeshChannels()) != 2 {
		t.Fatal("yeni belirteçle çekilmedi")
	}

	// Yedek bildirici kapatıldı: bellek ve dosya temizlenir.
	h.mu.Lock()
	h.off = true
	h.mu.Unlock()
	c3.heartbeatOnce(ctx)
	if c3.MeshChannels() != nil {
		t.Fatal("kanallar temizlenmedi")
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("dosya silinmedi: %v", err)
	}
}
