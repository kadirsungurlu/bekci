package engine

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Push toleransı: sinyal beklenen aralık + tolerans geçmeden DOWN olmaz;
// geçince olur. Tolerans aralık biriminde (testte ms) sayılır.
func TestPushGracePeriod(t *testing.T) {
	f := newFixture(t)
	f.e.now = time.Now
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	m := f.monitor(t, func(m *store.Monitor) {
		m.Type, m.Interval, m.PushToken = check.TypePush, 100, "tok-tolerans"
		m.Config = json.RawMessage(`{"grace_sec":300}`)
	})
	if err := f.e.Start(ctx); err != nil {
		t.Fatal(err)
	}
	if err := f.e.Push(ctx, "tok-tolerans", true, "", 5); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "push UP", func() bool {
		got, _ := f.st.GetMonitor(ctx, m.ID)
		return got.Status == store.StatusUp
	})
	// Aralık (100 ms) geçti, tolerans (300 ms) henüz dolmadı: hâlâ UP.
	time.Sleep(200 * time.Millisecond)
	if got, _ := f.st.GetMonitor(ctx, m.ID); got.Status != store.StatusUp {
		t.Fatalf("tolerans dolmadan DOWN olmamalı: %d", got.Status)
	}
	waitFor(t, "tolerans sonrası DOWN", func() bool {
		got, _ := f.st.GetMonitor(ctx, m.ID)
		return got.Status == store.StatusDown
	})
	cancel()
	f.e.Wait()
}

// Push ayarı: tolerans doğrulanır ve eski boş ayar değişmeden kalır.
func TestPushConfigNormalize(t *testing.T) {
	c, _ := check.Get(check.TypePush)
	if out, err := c.Normalize(json.RawMessage(`{}`)); err != nil || string(out) != "{}" {
		t.Errorf("boş ayar: %s %v", out, err)
	}
	if out, err := c.Normalize(json.RawMessage(`{"grace_sec":900}`)); err != nil || check.PushGrace(out) != 900 {
		t.Errorf("tolerans korunmalı: %s %v", out, err)
	}
	if _, err := c.Normalize(json.RawMessage(`{"grace_sec":-1}`)); err == nil {
		t.Error("negatif tolerans reddedilmeli")
	}
	if _, err := c.Normalize(json.RawMessage(`{"grace_sec":90000}`)); err == nil {
		t.Error("24 saatten uzun tolerans reddedilmeli")
	}
}

// Cron modu: ayar doğrulanır, saat dilimi varsayılanı dolar, bozuk ifade reddedilir.
func TestPushCronNormalize(t *testing.T) {
	c, _ := check.Get(check.TypePush)
	out, err := c.Normalize(json.RawMessage(`{"cron":" 0  2 * * * "}`))
	if err != nil || string(out) != `{"cron":"0 2 * * *","tz":"Europe/Istanbul"}` {
		t.Fatalf("cron: %s %v", out, err)
	}
	if check.PushSchedule(out) == nil {
		t.Fatal("zamanlama derlenmeli")
	}
	if out, _ := c.Normalize(json.RawMessage(`{"tz":"UTC"}`)); string(out) != "{}" || check.PushSchedule(out) != nil {
		t.Errorf("cronsuz tz atılmalı: %s", out)
	}
	for _, bad := range []string{`{"cron":"0 25 * * *"}`, `{"cron":"0 2 * *"}`, `{"cron":"0 2 * * *","tz":"Mars/Base"}`, `{"cron":"0 2 * * *","tz":"Local"}`, `{"cron":"CRON_TZ=UTC 0 2 * * *"}`} {
		if _, err := c.Normalize(json.RawMessage(bad)); err == nil {
			t.Errorf("reddedilmeli: %s", bad)
		}
	}
}

// Cron modu bekleme hesabı: sinyalden sonra sıradaki zaman + tolerans;
// kaçırılan zamandan sonra bir sonraki zaman; saat dilimi dikkate alınır.
func TestPushCronDelay(t *testing.T) {
	s, err := check.CompileCron("0 2 * * *", "Europe/Istanbul") // 02:00 TRT = 23:00 UTC
	if err != nil {
		t.Fatal(err)
	}
	at := func(v string) time.Time { tt, _ := time.Parse(time.RFC3339, v); return tt }
	grace := 10 * time.Minute
	cases := []struct {
		now    string
		signal bool
		want   time.Duration
	}{
		{"2026-12-15T22:00:00Z", true, time.Hour + grace},                     // 01:00 TRT sinyal: bu gece 02:00 + 10 dk
		{"2026-12-15T23:00:30Z", true, 24*time.Hour - 30*time.Second + grace}, // 02:00:30 sinyal: yarın
		{"2026-12-15T23:10:00Z", false, 24 * time.Hour},                       // 02:00 kaçırıldı, denetim 02:10: yarın 02:10
	}
	for _, c := range cases {
		if got := pushCronDelay(s, at(c.now), grace, c.signal); got != c.want {
			t.Errorf("%s sinyal=%v: %v, beklenen %v", c.now, c.signal, got, c.want)
		}
	}
	never, _ := check.CompileCron("0 0 30 2 *", "UTC")
	if got := pushCronDelay(never, at("2026-12-15T00:00:00Z"), 0, true); got != 24*time.Hour {
		t.Errorf("hiç gerçekleşmeyen ifade: %v", got)
	}
}
