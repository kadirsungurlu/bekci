package api

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// TestTelegramAckFlow: kod ile bağlama, düğmeyle onay ve erteleme, bağsız /
// izleyici / görmeyen kullanıcının reddi, işlem kaydı.
func TestTelegramAckFlow(t *testing.T) {
	admin, srv := setupAdminSrv(t)
	ctx := context.Background()
	m := admin.push("Telegram A")
	now := srv.now().Unix()
	if err := srv.store.OpenIncident(ctx, m.ID, now-60, "HTTP 503"); err != nil {
		t.Fatal(err)
	}
	id, err := srv.store.OpenIncidentID(ctx, m.ID)
	if err != nil || id == 0 {
		t.Fatalf("olay yok: %v", err)
	}
	data := func(p string) string { return p + itoa(id) }

	// Sahte Bot API: gönderilen yanıt metinlerini kaydeder.
	var mu sync.Mutex
	var sent []string
	tg := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		var p map[string]any
		json.Unmarshal(b, &p)
		mu.Lock()
		sent = append(sent, r.URL.Path+" "+p["text"].(string))
		mu.Unlock()
		w.Write([]byte(`{"ok":true}`))
	}))
	defer tg.Close()
	base := tg.URL + "/botX"
	last := func() string { mu.Lock(); defer mu.Unlock(); return sent[len(sent)-1] }
	click := func(from int64, d string) string {
		var u tgUpdate
		json.Unmarshal([]byte(`{"update_id":1,"callback_query":{"id":"q","data":"`+d+`","from":{"id":`+itoa(from)+`}}}`), &u)
		srv.telegramUpdate(ctx, base, u)
		return last()
	}

	// Bağsız hesap reddedilir.
	if got := click(111, data("bk:a:")); !strings.Contains(got, "bağlı değil") {
		t.Fatalf("bağsız: %q", got)
	}
	// Kod al, botta /start ile bağla.
	var code struct {
		Code string `json:"code"`
	}
	admin.mustDo("POST", "/api/auth/telegram/code", nil, &code, 200)
	var msg tgUpdate
	json.Unmarshal([]byte(`{"update_id":2,"message":{"text":"/start `+strings.ToLower(code.Code)+`","from":{"id":111,"username":"kadir_tg"},"chat":{"id":111,"type":"private"}}}`), &msg)
	srv.telegramUpdate(ctx, base, msg)
	if got := last(); !strings.Contains(got, "sendMessage") || !strings.Contains(got, "bağlandı") {
		t.Fatalf("bağlama: %q", got)
	}
	// Aynı kod ikinci kez kullanılamaz.
	srv.telegramUpdate(ctx, base, msg)
	if got := last(); !strings.Contains(got, "geçersiz") {
		t.Fatalf("kod yeniden: %q", got)
	}
	var st struct {
		Linked bool               `json:"linked"`
		Link   store.TelegramLink `json:"link"`
	}
	admin.mustDo("GET", "/api/auth/telegram", nil, &st, 200)
	if !st.Linked || st.Link.TgUserID != 111 || st.Link.TgUsername != "kadir_tg" {
		t.Fatalf("bağ durumu: %+v", st)
	}

	// Erteleme, sonra onay.
	if got := click(111, data("bk:s:")); !strings.Contains(got, "answerCallbackQuery") || !strings.Contains(got, "ertelendi") {
		t.Fatalf("erteleme: %q", got)
	}
	inc, _ := srv.store.GetIncident(ctx, id)
	if inc.SnoozedUntil < now+3500 {
		t.Fatalf("susturma: %d", inc.SnoozedUntil)
	}
	if got := click(111, data("bk:a:")); !strings.Contains(got, "onaylandı") {
		t.Fatalf("onay: %q", got)
	}
	inc, _ = srv.store.GetIncident(ctx, id)
	if inc.AckedAt == 0 || inc.AckedBy != "kadir" {
		t.Fatalf("onay kaydı: %+v", inc)
	}
	var audit []store.AuditEntry
	admin.mustDo("GET", "/api/audit?action=incident.ack", nil, &audit, 200)
	found := false
	for _, a := range audit {
		if a.Action == "incident.ack" && a.IP == "telegram" && strings.Contains(a.Detail, "Telegram: 111") {
			found = true
		}
	}
	if !found {
		t.Fatalf("işlem kaydı yok: %+v", audit)
	}

	// İzleyiciye bağlı hesap onaylayamaz.
	_, viewer := admin.newUser("izleyici-tg", store.RoleViewer, nil)
	if err := srv.store.SetTelegramLink(ctx, viewer.ID, 222, "", now); err != nil {
		t.Fatal(err)
	}
	if got := click(222, data("bk:a:")); !strings.Contains(got, "yetkiniz yok") {
		t.Fatalf("izleyici: %q", got)
	}
	// Bozuk veri.
	if got := click(111, "bk:a:abc"); !strings.Contains(got, "Geçersiz") {
		t.Fatalf("bozuk: %q", got)
	}
	// Bağlantıyı kaldır.
	admin.mustDo("DELETE", "/api/auth/telegram", nil, nil, 200)
	if got := click(111, data("bk:a:")); !strings.Contains(got, "bağlı değil") {
		t.Fatalf("kaldırma sonrası: %q", got)
	}
}
