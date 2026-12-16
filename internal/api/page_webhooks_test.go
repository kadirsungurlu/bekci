package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"sync"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// E-posta aboneliği kapalıyken de webhook abonesine imzalı özet gider.
func TestPageWebhooks(t *testing.T) {
	var mu sync.Mutex
	var got []*http.Request
	var bodies [][]byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		mu.Lock()
		got = append(got, r)
		bodies = append(bodies, b)
		mu.Unlock()
	}))
	defer srv.Close()

	se := setupSubs(t, 0)
	base := fmt.Sprintf("/api/status-pages/%d/webhooks", se.pageID)
	se.mustDo("POST", base, map[string]string{"kind": "slack", "url": srv.URL + "/x"}, nil, 400)
	se.mustDo("POST", base, map[string]string{"kind": "webhook", "url": "ftp://ornek.com/"}, nil, 400)
	se.mustDo("POST", base, map[string]string{"kind": "sms", "url": srv.URL}, nil, 400)
	var created struct {
		ID     int64  `json:"id"`
		Secret string `json:"secret"`
	}
	se.mustDo("POST", base, map[string]string{"kind": "webhook", "url": srv.URL + "/hook"}, &created, 201)
	if !strings.HasPrefix(created.Secret, "whsec_") {
		t.Fatalf("sır yok: %+v", created)
	}
	var list []map[string]any
	se.mustDo("GET", base, nil, &list, 200)
	if len(list) != 1 || list[0]["secret"] != nil {
		t.Fatalf("liste yanlış ya da sır sızıyor: %v", list)
	}

	se.event(notify.KindDown, 11)
	waitFor(t, "webhook isteği", func() bool { mu.Lock(); defer mu.Unlock(); return len(got) == 1 })
	mu.Lock()
	r, body := got[0], bodies[0]
	mu.Unlock()
	sig := r.Header.Get("X-Bekci-Signature")
	tpart, _, _ := strings.Cut(strings.TrimPrefix(sig, "t="), ",")
	ts, _ := strconv.ParseInt(tpart, 10, 64)
	if sig == "" || webhookSignature(created.Secret, ts, body) != sig {
		t.Fatalf("imza yanlış: %q", sig)
	}
	var payload struct {
		Page   struct{ Slug, URL string }
		Events []webhookEvent
	}
	if err := json.Unmarshal(body, &payload); err != nil || payload.Page.Slug != "durum" || len(payload.Events) != 1 ||
		payload.Events[0].Kind != "down" || payload.Events[0].Name != "Web Sitesi" {
		t.Fatalf("gövde yanlış: %s", body)
	}
	if strings.Contains(string(body), "gizli.example") || strings.Contains(string(body), "10.0.0.5") {
		t.Fatalf("iç ayrıntı sızdı: %s", body)
	}
	waitFor(t, "son gönderim kaydı", func() bool {
		var l []store.PageWebhook
		se.mustDo("GET", base, nil, &l, 200)
		return len(l) == 1 && l[0].LastAt > 0 && l[0].LastError == ""
	})

	if c := se.do("DELETE", fmt.Sprintf("%s/%d", base, created.ID), nil, nil); c != 204 {
		t.Fatalf("silme %d", c)
	}
	if c := se.do("DELETE", fmt.Sprintf("%s/%d", base, created.ID), nil, nil); c != 404 {
		t.Fatalf("ikinci silme %d", c)
	}
}

func TestWebhookBodySlack(t *testing.T) {
	p := store.StatusPage{Slug: "s", Title: "A<b>", Lang: "en"}
	b := webhookBody("slack", p, "https://x.test/durum/s", []subItem{{kind: "maintenance", name: "DB & <x>"}})
	var m map[string]string
	if err := json.Unmarshal(b, &m); err != nil || !strings.Contains(m["text"], "<https://x.test/durum/s|A&lt;b&gt;>") ||
		!strings.Contains(m["text"], "Scheduled maintenance: DB &amp; &lt;x&gt;") {
		t.Fatalf("slack gövdesi: %s", b)
	}
}
