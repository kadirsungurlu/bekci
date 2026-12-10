package probe

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"sync"
)

// Yedek kanalların ajandaki kopyası (444c). Panelden gelen şifreli yük olduğu
// gibi PROBE_STATE_DIR/uptime.mesh-channels.json dosyasına (0600) yazılır;
// çözülmüş hâli yalnız bellekte durur. Açılışta dosya ajanın belirteciyle
// çözülemiyorsa (belirteç yenilenmiş) silinir. Kalp atışı yanıtındaki
// channels_version değişince yük yeniden çekilir; boş gelirse (ajan artık yedek
// bildirici değil) bellek ve dosya temizlenir.

const meshChannelsFileName = "uptime.mesh-channels.json"

// meshChannelStore yalnız heartbeatLoop goroutine'i yazar; MeshChannels başka
// goroutine'lerden (ileride lider seçimi, 445) okur.
type meshChannelStore struct {
	mu      sync.Mutex
	version string
	chans   []MeshChannel
}

func (c *Client) meshChannelsPath() string {
	if c.cfg.StateDir == "" {
		return ""
	}
	return filepath.Join(c.cfg.StateDir, meshChannelsFileName)
}

// MeshChannels ajanın elindeki yedek kanalların kopyası (yoksa nil).
func (c *Client) MeshChannels() []MeshChannel {
	s := &c.hb.chans
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.chans == nil {
		return nil
	}
	out := make([]MeshChannel, len(s.chans))
	copy(out, s.chans)
	return out
}

func (c *Client) setMeshChannels(version string, chans []MeshChannel) {
	s := &c.hb.chans
	s.mu.Lock()
	s.version, s.chans = version, chans
	s.mu.Unlock()
}

func (c *Client) meshChannelsVersion() string {
	s := &c.hb.chans
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.version
}

// clearMeshChannels belleği ve dosyayı temizler.
func (c *Client) clearMeshChannels() {
	c.setMeshChannels("", nil)
	if p := c.meshChannelsPath(); p != "" {
		if err := os.Remove(p); err != nil && !errors.Is(err, os.ErrNotExist) {
			c.log.Warn("yedek kanal dosyası silinemedi", "dosya", p, "hata", err)
		}
	}
}

// loadMeshChannels açılışta dosyadaki yükü belirteçle çözer; çözülemezse siler.
func (c *Client) loadMeshChannels() {
	p := c.meshChannelsPath()
	if p == "" {
		return
	}
	data, err := os.ReadFile(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			c.log.Warn("yedek kanal dosyası okunamadı", "dosya", p, "hata", err)
		}
		return
	}
	var r MeshChannelsResponse
	var chans []MeshChannel
	if err = json.Unmarshal(data, &r); err == nil {
		chans, err = OpenMeshChannels(c.cfg.Token, r.Self, r)
	}
	if err != nil {
		c.log.Info("yedek kanal dosyası bu belirteçle çözülemedi (belirteç yenilenmiş olabilir), silindi", "dosya", p)
		c.clearMeshChannels()
		return
	}
	c.setMeshChannels(r.Version, chans)
}

// syncMeshChannels kalp atışı yanıtındaki sürümle eldekini karşılaştırır.
func (c *Client) syncMeshChannels(ctx context.Context, version string) {
	cur := c.meshChannelsVersion()
	if version == cur {
		return
	}
	if version == "" {
		c.clearMeshChannels()
		return
	}
	var r MeshChannelsResponse
	status, err := c.call(ctx, http.MethodGet, "/api/probe/mesh/channels", nil, &r)
	if err != nil {
		return // sonraki kalp atışında yeniden
	}
	switch status {
	case http.StatusOK:
	case http.StatusForbidden, http.StatusNotFound:
		c.clearMeshChannels()
		return
	default:
		return
	}
	chans, err := OpenMeshChannels(c.cfg.Token, r.Self, r)
	if err != nil {
		c.log.Warn("yedek kanallar çözülemedi", "hata", err)
		return
	}
	if p := c.meshChannelsPath(); p != "" {
		data, _ := json.Marshal(r)
		if err := writeFileAtomic(p, data); err != nil {
			c.log.Info("yedek kanal dosyası yazılamadı; yalnız bellekte", "dosya", p, "hata", err)
		}
	}
	c.setMeshChannels(r.Version, chans)
	c.log.Info("yedek kanallar güncellendi", "kanal", len(chans))
}
