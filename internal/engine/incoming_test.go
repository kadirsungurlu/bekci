package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/incoming"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

func incPayload(t *testing.T, fps ...string) *incoming.Payload {
	t.Helper()
	var al []string
	for _, fp := range fps {
		al = append(al, fmt.Sprintf(`{"status":"firing","fingerprint":%q,"labels":{"alertname":"A%s","severity":"critical"},"annotations":{"summary":"%s yüksek"},"startsAt":"2026-09-27T10:00:00Z","endsAt":"0001-01-01T00:00:00Z"}`, fp, fp, fp))
	}
	p, err := incoming.Parse([]byte(`{"version":"4","status":"firing","receiver":"bekci","alerts":[` + strings.Join(al, ",") + `]}`))
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// D7: auto_resolve_min boyunca yeniden firing gelmeyen uyarının olayı
// "zaman aşımıyla" kapanır, düzelme bildirimi gider; yenilenen açık kalır.
func TestIncomingAutoResolve(t *testing.T) {
	f := newFixture(t)
	ctx := context.Background()
	m := f.monitor(t, func(m *store.Monitor) {
		m.Name, m.Type = "Prometheus", check.TypeIncoming
		m.Config = json.RawMessage(`{"down_severities":["critical"],"auto_resolve_min":30}`)
	})
	r := f.runnerFor(t, m.ID)
	if d := r.incomingDelay(); d != 60*time.Millisecond {
		t.Fatalf("tarama aralığı %v", d)
	}
	if _, err := r.handleIncoming(incPayload(t, "a1", "a2")); err != nil {
		t.Fatal(err)
	}
	open, err := f.st.OpenIncomingAlerts(ctx, m.ID)
	if err != nil || len(open) != 2 {
		t.Fatalf("açık uyarı %d %v", len(open), err)
	}
	ids := map[string]int64{}
	for _, a := range open {
		ids[a.Fingerprint] = a.IncidentID
	}
	f.clock = f.clock.Add(20 * time.Minute)
	r.handleIncoming(incPayload(t, "a2")) // a2 yenilendi
	f.clock = f.clock.Add(15 * time.Minute)
	r.incomingAutoResolve()

	open, _ = f.st.OpenIncomingAlerts(ctx, m.ID)
	if len(open) != 1 || open[0].Fingerprint != "a2" {
		t.Fatalf("yalnız a2 açık kalmalıydı: %+v", open)
	}
	evs, err := f.st.IncidentEvents(ctx, ids["a1"])
	if err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(evs, func(e store.IncidentEvent) bool {
		return e.Kind == store.EventUp && e.Message == IncomingAutoResolveMsg
	}) {
		t.Fatalf("zaman aşımı kaydı yok: %+v", evs)
	}
	want := []string{notify.KindIncoming, notify.KindIncoming, notify.KindIncomingResolved}
	if got := f.n.monitorKinds(m.ID); !slices.Equal(got, want) {
		t.Fatalf("bildirimler %v, beklenen %v", got, want)
	}
	if r.m.Status != store.StatusDown {
		t.Fatalf("a2 açıkken durum DOWN olmalı: %d", r.m.Status)
	}
	f.clock = f.clock.Add(31 * time.Minute)
	r.incomingAutoResolve()
	if open, _ = f.st.OpenIncomingAlerts(ctx, m.ID); len(open) != 0 {
		t.Fatalf("a2 de kapanmalıydı: %+v", open)
	}
	if r.m.Status != store.StatusUp {
		t.Fatalf("durum UP olmalı: %d", r.m.Status)
	}
	// Kapalıyken (0) tarama hiçbir şey yapmaz ve runner bekler.
	r.m.Config = json.RawMessage(`{"down_severities":["critical"]}`)
	if r.incomingDelay() != incomingIdle {
		t.Fatal("auto_resolve kapalıyken boşta beklemeli")
	}
}
