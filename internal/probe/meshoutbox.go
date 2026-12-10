package probe

import (
	"context"
	"net/http"
	"sync"

	"github.com/kadirsungurlu/bekci/internal/mesh"
)

// Outbox (446): Main'e ulaşılamazken yedek kanaldan gönderilen bildirimler
// bellekte tutulur; Main'e yeniden ulaşılınca POST /api/probe/mesh/outbox ile
// yüklenir. Main bunları olay geçmişine "<probe> bildirdi" olarak yazar ve aynı
// kesinti için kendi bildirimini göndermez (çift bildirim olmaz).

// MeshOutboxMax ajanda bekleyen en çok kayıt (eskiler düşer).
const MeshOutboxMax = 20

// MeshOutboxItem yedek kanaldan gönderilmiş bir bildirim.
type MeshOutboxItem struct {
	SentAt   int64       `json:"sent_at"`  // unix sn
	Channels int         `json:"channels"` // başarılı kanal sayısı
	Report   mesh.Report `json:"report"`
}

// MeshOutboxBody POST /api/probe/mesh/outbox gövdesi.
type MeshOutboxBody struct {
	Items []MeshOutboxItem `json:"items"`
}

type meshOutbox struct {
	mu    sync.Mutex
	items []MeshOutboxItem
}

func (c *Client) outbox() *meshOutbox { return &c.ob }

// QueueMeshOutbox gönderilmiş yedek bildirimi Main'e yüklenmek üzere kuyruğa alır.
func (c *Client) QueueMeshOutbox(it MeshOutboxItem) {
	o := c.outbox()
	o.mu.Lock()
	defer o.mu.Unlock()
	o.items = append(o.items, it)
	if n := len(o.items) - MeshOutboxMax; n > 0 {
		o.items = append([]MeshOutboxItem(nil), o.items[n:]...)
	}
}

// MeshOutboxLen bekleyen kayıt sayısı.
func (c *Client) MeshOutboxLen() int {
	o := c.outbox()
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.items)
}

// FlushMeshOutbox bekleyen kayıtları Main'e yükler. 2xx, 404 (eski panel, uç
// yok), 403 (artık yedek bildirici değil) ya da 400 (gövde reddedildi) kuyruğu
// boşaltır; diğer hatalarda kayıtlar bir sonraki denemeye kalır.
// Yükleme sırasında eklenen kayıtlar korunur.
func (c *Client) FlushMeshOutbox(ctx context.Context) error {
	o := c.outbox()
	o.mu.Lock()
	items := append([]MeshOutboxItem(nil), o.items...)
	o.mu.Unlock()
	if len(items) == 0 {
		return nil
	}
	status, err := c.call(ctx, http.MethodPost, "/api/probe/mesh/outbox", MeshOutboxBody{Items: items}, nil)
	if err != nil {
		return err
	}
	drop := status == http.StatusNotFound || status == http.StatusForbidden || status == http.StatusBadRequest
	if !drop && (status < 200 || status > 299) {
		return &statusError{status}
	}
	o.mu.Lock()
	o.items = o.items[min(len(items), len(o.items)):]
	o.mu.Unlock()
	return nil
}
