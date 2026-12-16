package notify

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// Toplu kesinti özeti (ÜRÜN-46): pencerede birden çok kesinti tek ileti olur,
// her olayın işlem geçmişine ayrı kayıt düşer; tek kesinti olağan gider.
func TestGroupSummary(t *testing.T) {
	f := newRulesFixture(t, func(n *store.Notification) { n.GroupSec = 60 }, true)
	f.d.groupWait = 100 * time.Millisecond
	ctx := context.Background()
	m2 := store.Monitor{Name: "api", Type: "http", Active: true, Interval: 60, RetryInterval: 60, Timeout: 30,
		Config: json.RawMessage(`{"url":"https://example.org"}`)}
	if err := f.st.CreateMonitor(ctx, &m2, []int64{f.ch.ID}); err != nil {
		t.Fatal(err)
	}
	inc1, _ := f.st.StartIncident(ctx, f.m.ID, f.clock.Unix(), "HTTP 500")
	inc2, _ := f.st.StartIncident(ctx, m2.ID, f.clock.Unix(), "zaman aşımı")
	f.d.Notify(Event{Kind: KindDown, MonitorID: f.m.ID, MonitorName: f.m.Name, Message: "HTTP 500", Time: f.clock, IncidentID: inc1})
	f.d.Notify(Event{Kind: KindDown, MonitorID: m2.ID, MonitorName: m2.Name, Message: "zaman aşımı", Time: f.clock, IncidentID: inc2})
	f.d.Wait(5 * time.Second)
	if got := f.sink.events(); len(got) != 1 || got[0] != KindDown {
		t.Fatalf("tek özet bekleniyordu: %v", got)
	}
	p := f.sink.last()
	if !strings.Contains(p.Text, "2 izleyici çalışmıyor") || !strings.Contains(p.Text, "site") || !strings.Contains(p.Text, "api") {
		t.Fatalf("özet metni: %q", p.Text)
	}
	for _, inc := range []int64{inc1, inc2} {
		dd := f.deliveries(t, inc)
		if len(dd) != 1 || !dd[0].OK || dd[0].Grouped != 2 {
			t.Fatalf("olay %d kayıtları: %+v", inc, dd)
		}
		if ok, _ := f.st.Delivered(ctx, inc, f.ch.ID, KindDown); !ok {
			t.Fatalf("olay %d teslimatı yazılmadı", inc)
		}
	}

	// Pencerede tek düzelme: olağan bildirim.
	f.st.ResolveIncident(ctx, f.m.ID, f.clock.Unix()+60)
	f.notify(KindUp, inc1)
	if got := f.sink.events(); len(got) != 2 || got[1] != KindUp {
		t.Fatalf("düzelme gitmeliydi: %v", got)
	}
	if p := f.sink.last(); strings.Contains(p.Text, "izleyici tekrar") || !strings.Contains(p.Text, "site") {
		t.Fatalf("tek düzelme özet olmamalı: %q", p.Text)
	}
	if dd := f.deliveries(t, inc1); len(dd) != 2 || dd[1].Grouped != 0 || !dd[1].OK {
		t.Fatalf("düzelme kaydı: %+v", dd)
	}
}
