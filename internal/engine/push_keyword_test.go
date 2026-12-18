package engine

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// ÜRÜN-128: başarılı push sinyalinin gövdesi anahtar sözcüklerle denetlenir.
func TestPushBodyKeyword(t *testing.T) {
	f := newFixture(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := f.monitor(t, func(m *store.Monitor) {
		m.Type, m.Interval, m.PushToken = check.TypePush, 100000, "tok-kw"
		m.Config = json.RawMessage(`{"body_keyword_down":"error","body_keyword_up":"backup ok"}`)
	})
	if err := f.e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	status := func(want int, prefix string) func() bool {
		return func() bool {
			got, _ := f.st.GetMonitor(ctx, m.ID)
			return got.Status == want && strings.HasPrefix(got.LastMessage, prefix)
		}
	}
	push := func(body *store.PushOutput) {
		t.Helper()
		if err := f.e.PushOutput(ctx, "tok-kw", true, "", -1, body); err != nil {
			t.Fatal(err)
		}
	}
	push(&store.PushOutput{Body: "Backup OK, 3 dosya", Size: 18})
	waitFor(t, "beklenen sözcük var -> UP", status(store.StatusUp, "Push alındı"))
	push(&store.PushOutput{Body: "Backup OK ama ERROR: disk", Size: 25})
	waitFor(t, "hata sözcüğü -> DOWN", status(store.StatusDown, "Push gövdesinde hata sözcüğü"))
	if po, _ := f.st.GetPushOutput(ctx, m.ID); po == nil || po.Up {
		t.Fatalf("saklanan çıktı down olmalı: %+v", po)
	}
	push(&store.PushOutput{Body: "Backup ok", Size: 9})
	waitFor(t, "düzeldi", status(store.StatusUp, "Push alındı"))
	push(nil)
	waitFor(t, "gövde yok -> DOWN", status(store.StatusDown, "Push gövdesi boş"))
	push(&store.PushOutput{Body: "bitti", Size: 5})
	waitFor(t, "beklenen sözcük yok -> DOWN", status(store.StatusDown, "Push gövdesinde beklenen sözcük yok"))
	cancel()
	f.e.Wait()
}

func TestPushKeywordNormalize(t *testing.T) {
	c, _ := check.Get(check.TypePush)
	out, err := c.Normalize(json.RawMessage(`{"body_keyword_down":"  FAIL  "}`))
	if err != nil || !strings.Contains(string(out), `"body_keyword_down":"FAIL"`) {
		t.Fatalf("kırpma: %s %v", out, err)
	}
	if _, err := c.Normalize(json.RawMessage(`{"body_keyword_up":"` + strings.Repeat("a", 201) + `"}`)); err == nil {
		t.Fatal("201 karakter reddedilmeli")
	}
	if ok, _ := check.PushBodyVerdict(json.RawMessage(`{}`), "", false); !ok {
		t.Fatal("sözcüksüz ayar her zaman geçer")
	}
}
