package api

import (
	"context"
	"fmt"
	"os"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/kadirsungurlu/bekci/internal/store"
)

// 1000 izleyicide /api/mobile/home süresi (hedef < 300 ms). Yalnız elle:
// BEKCI_PERF_MOBIL=1 UPTIME_TEST_PG=<timescale ya da düz PG> [BEKCI_PERF_MON=1000].
func TestMobileHomeScale(t *testing.T) {
	if os.Getenv("BEKCI_PERF_MOBIL") == "" {
		t.Skip("BEKCI_PERF_MOBIL yok")
	}
	n := 1000
	if v := os.Getenv("BEKCI_PERF_MON"); v != "" {
		fmt.Sscan(v, &n)
	}
	f := newServersEnv(t)
	ctx := context.Background()
	now := time.Now().Unix()
	work := make(chan int)
	var wg sync.WaitGroup
	var mu sync.Mutex
	var firstErr error
	for range 12 {
		wg.Go(func() {
			for i := range work {
				m := store.Monitor{Name: fmt.Sprintf("Site %04d", i), Type: "push", Active: true, Interval: 86400 * 1000, Timeout: 10} // test motoru ms birimli: süre dolmasın
				err := f.st.CreateMonitor(ctx, &m, nil)
				for k := 0; err == nil && k < 24+29; k++ {
					at := now - int64(k)*3600
					if k >= 24 {
						at = now - int64(k-23)*86400
					}
					st, ping := store.StatusUp, int64(80+k)
					if (i%20 == 0 && k == 0) || (i%7 == 0 && k == 30) {
						st, ping = store.StatusDown, -1
					}
					err = f.st.RecordBeat(ctx, store.BeatUpdate{Beat: store.Beat{MonitorID: m.ID, Time: at, Status: st, PingMs: ping}})
				}
				if err != nil {
					mu.Lock()
					firstErr = err
					mu.Unlock()
				}
			}
		})
	}
	for i := range n {
		work <- i
	}
	close(work)
	wg.Wait()
	if firstErr != nil {
		t.Fatal(firstErr)
	}
	if f.st.DBMode() == store.DBModeTimescale {
		// Canlıdaki gibi: yenileme politikası geçmişi özete işlemiş, gerçek zamanlı
		// kısım yalnız içinde bulunulan saat.
		for _, q := range []string{
			fmt.Sprintf("CALL refresh_continuous_aggregate('stats_hourly_ts', NULL, CAST(%d AS BIGINT))", now-now%3600),
			fmt.Sprintf("CALL refresh_continuous_aggregate('stats_daily_utc', NULL, CAST(%d AS BIGINT))", now-now%86400),
		} {
			if _, err := f.st.SQLDB().ExecContext(ctx, q); err != nil {
				t.Fatal(err)
			}
		}
	}
	if os.Getenv("BEKCI_PERF_EXPLAIN") != "" {
		rows, err := f.st.SQLDB().QueryContext(ctx, fmt.Sprintf("EXPLAIN ANALYZE SELECT monitor_id, bucket, up, down, ping_sum, ping_count, ping_min, ping_max FROM stats_hourly WHERE bucket >= %d ORDER BY monitor_id, bucket", hourStart(time.Now())))
		if err == nil {
			for rows.Next() {
				var l string
				rows.Scan(&l)
				fmt.Fprintln(os.Stderr, "EXPLAIN", l)
			}
			rows.Close()
		}
	}
	for _, q := range []struct {
		n string
		f func() error
	}{
		{"ListMonitors", func() error { _, err := f.st.ListMonitors(ctx); return err }},
		{"HourlyAll", func() error { _, err := f.st.HourlyAll(ctx, hourStart(time.Now())); return err }},
		{"DialDays", func() error { _, err := f.st.DialDays(ctx, nil, now-29*86400); return err }},
		{"IncidentSpans", func() error { _, err := f.st.IncidentSpans(ctx, now-29*86400); return err }},
		{"Count", func() error { _, err := f.st.CountIncidentsSince(ctx, now-86400); return err }},
	} {
		var ds []time.Duration
		for range 5 {
			st := time.Now()
			if err := q.f(); err != nil {
				t.Fatal(err)
			}
			ds = append(ds, time.Since(st))
		}
		slices.Sort(ds)
		t.Logf("BEKCI_PERF_MOBIL %s medyan %v (mod %s)", q.n, ds[2], f.st.DBMode())
	}
	_, lr, _ := f.env.mobileLogin(f, map[string]any{"username": "kadir", "password": "cok-gizli-sifre"})
	call := func() (time.Duration, int) {
		start := time.Now()
		st, data := f.env.mobile("GET", "/api/mobile/home", lr.Token, nil)
		if st != 200 {
			t.Fatalf("home: %d %.300s", st, data)
		}
		return time.Since(start), len(data)
	}
	call() // ısınma
	var cold, warm []time.Duration
	size := 0
	for range 5 {
		f.s.mdial.mu.Lock()
		f.s.mdial.m = nil
		f.s.mdial.mu.Unlock()
		d, sz := call()
		cold, size = append(cold, d), sz
		d, _ = call()
		warm = append(warm, d)
	}
	slices.Sort(cold)
	slices.Sort(warm)
	t.Logf("BEKCI_PERF_MOBIL %d izleyici: önbelleksiz kadran medyan %v (en çok %v), önbellekli medyan %v, yanıt %d bayt",
		n, cold[2], cold[4], warm[2], size)
	// Hedef olağan yol: kadran 60 sn önbellekte (uygulama yenilemesi). Önbelleksiz
	// ilk istek günlük özeti de okur; yalnız günlüğe yazılır.
	if warm[2] > 300*time.Millisecond {
		t.Errorf("hedef aşıldı: %v", warm[2])
	}
}
