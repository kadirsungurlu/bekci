// Package engine monitörleri zamanlar, kontrol sonuçlarını durum makinesinden
// geçirir, olayları (incident) yönetir ve bildirimleri tetikler.
//
// Her aktif monitör kendi goroutine'inde (runner) çalışır. Bir runner'ın tüm
// durumu yalnızca kendi goroutine'inde değişir; push sinyalleri de kanal
// üzerinden aynı goroutine'e iletilir. Bu yüzden runner içinde kilit yoktur.
package engine

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/maintenance"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/schedule"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Notifier bildirimleri gönderir (testlerde sahtesi kullanılır).
type Notifier interface{ Notify(notify.Event) }

type Config struct {
	MaxConcurrent int           // aynı anda en fazla kaç kontrol çalışır
	BaseURL       string        // bildirimlerdeki bağlantılar için, ör. https://bekci.alanadi.com
	Unit          time.Duration // aralık birimi; üretimde saniye, testlerde daha kısa
}

type Engine struct {
	store    *store.Store
	notifier Notifier
	hub      *Hub
	log      *slog.Logger
	cfg      Config
	sem      chan struct{}
	// pushStarts push monitörlerinin /start zamanı (mu altında; bitti/hata
	// sinyalinde silinir).
	pushStarts map[int64]time.Time
	settings   atomic.Pointer[store.AppSettings]
	maint      atomic.Pointer[maintenance.Index] // aktif bakım pencereleri (ReloadMaintenance)
	maintTags  atomic.Bool                       // etiketle seçim yapan etkin bakım var (TagsChanged)
	now        func() time.Time

	mu      sync.Mutex
	ctx     context.Context
	runners map[int64]*runner
	gone    map[int64]time.Time // bağlantısı kopan kontrol noktaları ve kopma anı (SetProbeConnected)
	// heartbeats son kalp atışı (ProbeHeartbeat); mainDown kalp atışı kesilen
	// probe'lar ve kesilme anı (scanProbes). Bkz. probes.go.
	heartbeats map[int64]time.Time
	rate       resultRate // canlı topoloji: saniyedeki sonuç (rate.go)
	pings      pingHist   // canlı topoloji: son kontrol süreleri (pinghist.go)
	mainDown   map[int64]time.Time
	oob        map[int64]bool // OOB hattındaki ajanlar (uplink.go; sonuçları karara katılmaz)
	meshEv     meshEval       // mesh kararı (watchProbes döngüsü)
	meshOutMu  sync.Mutex
	meshOut    []meshOutboxEntry     // 446: ajanların yedek kanaldan bildirdikleri (MeshOutbox)
	monLocks   map[int64]*sync.Mutex // monitör başına: Reload/Remove/start sıraya girer (bkz. lockMonitor)
	retired    map[int64]retiredLocs // durdurulan çok konumlu runner'ların konum sonuçları (bkz. adoptLocations)
	early      map[int64][]earlyItem // runner'ı yeni konumu henüz yüklememişken gelen sonuçlar (bkz. adoptEarly)

	jobs *jobsSignal // kontrol noktası iş listesi sürümü (jobs.go)

	bg              sync.WaitGroup // arka plan işleri (watchProbes, domainLoop)
	probeWatchEvery time.Duration  // kontrol noktası durum taraması; testlerde kısaltılır

	domain DomainLookup // alan adı bitiş sorgusu (nil = kapalı; bkz. domain.go)
}

func New(st *store.Store, n Notifier, hub *Hub, log *slog.Logger, cfg Config) *Engine {
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 50
	}
	if cfg.Unit <= 0 {
		cfg.Unit = time.Second
	}
	e := &Engine{
		store: st, notifier: n, hub: hub, log: log, cfg: cfg,
		sem:        make(chan struct{}, cfg.MaxConcurrent),
		now:        time.Now,
		runners:    map[int64]*runner{},
		monLocks:   map[int64]*sync.Mutex{},
		gone:       map[int64]time.Time{},
		heartbeats: map[int64]time.Time{},
		mainDown:   map[int64]time.Time{},
		retired:    map[int64]retiredLocs{},
		early:      map[int64][]earlyItem{},
		jobs:       newJobsSignal(),

		// Kalp atışı eşiği (vars. 15 sn) içinde yakalansın; tarama tek sorgu.
		probeWatchEvery: time.Second,
	}
	def := store.DefaultSettings()
	e.settings.Store(&def)
	return e
}

// Start aktif monitörleri başlatır. ctx iptal edilince tüm runner'lar durur.
func (e *Engine) Start(ctx context.Context) error {
	if s, err := e.store.LoadSettings(ctx); err == nil {
		e.settings.Store(&s)
		check.SetUserAgent(s.CheckUserAgent)
	}
	if err := e.ReloadMaintenance(ctx); err != nil {
		e.log.Error("bakım pencereleri yüklenemedi", "hata", err)
	}
	monitors, err := e.store.ListMonitors(ctx)
	if err != nil {
		return err
	}
	e.loadHeartbeats(ctx)
	e.mu.Lock()
	e.ctx = ctx
	e.mu.Unlock()
	e.bg.Add(1)
	go e.watchProbes(ctx) // kontrol noktalarının çevrimiçi/çevrimdışı değişimleri (probes.go)
	e.bg.Add(1)
	go func() {
		defer e.bg.Done()
		e.seedPings(ctx)
	}()
	e.bg.Add(1)
	go e.maintTagLoop(ctx) // etiketle seçilen bakımların üyeliği (maintenance.go)
	if e.domain != nil {
		e.bg.Add(1)
		go e.domainLoop(ctx) // alan adı bitiş sorguları (domain.go)
	}
	n := 0
	for _, m := range monitors {
		if m.Active {
			unlock := e.lockMonitor(m.ID)
			err := e.start(m)
			unlock()
			if err != nil {
				e.log.Error("monitör başlatılamadı", "monitor", m.Name, "hata", err)
				continue
			}
			n++
		}
	}
	e.log.Info("kontrol motoru başladı", "aktif_monitor", n)
	return nil
}

// Settings geçerli uygulama ayarları (açılışta yüklenen, SetSettings ile güncellenen).
func (e *Engine) Settings() store.AppSettings { return *e.settings.Load() }

// SetSettings ayarlar değişince çağrılır (SSL eşikleri anında geçerli olur).
func (e *Engine) SetSettings(s store.AppSettings) {
	old := e.settings.Swap(&s)
	check.SetUserAgent(s.CheckUserAgent)
	if old != nil && old.LocalLocationName != s.LocalLocationName {
		go e.reloadLocalLocations()
	}
}

// LocalLocationName ana sunucunun konum adı: ayardaki ad, boşsa LocalName
// (varsayılan; API ve bildirim dile göre çevirir).
func (e *Engine) LocalLocationName() string {
	if n := e.Settings().LocalLocationName; n != "" {
		return n
	}
	return LocalName
}

// reloadLocalLocations ana sunucu konum adı değişince ana sunucuyu konum
// olarak içeren runner'ları yeniden başlatır (konum sonuçları adoptLocations
// ile korunur; ad runner'ın konum kümesine başlangıçta yazılır).
func (e *Engine) reloadLocalLocations() {
	e.mu.Lock()
	ctx := e.ctx
	var ids []int64
	for id, r := range e.runners {
		if r.locs != nil && r.locs.local != nil {
			ids = append(ids, id)
		}
	}
	e.mu.Unlock()
	if ctx == nil || ctx.Err() != nil {
		return
	}
	for _, id := range ids {
		if err := e.Reload(ctx, id); err != nil {
			e.log.Error("monitör yeniden başlatılamadı", "monitor_id", id, "hata", err)
		}
	}
}

// Reload monitör eklendi/düzenlendi/durduruldu/başlatıldıktan sonra çağrılır.
//
// Aynı monitör için eşzamanlı Reload/Remove çağrıları sıraya girer: aksi
// halde eski ayarı okuyan çağrı, yeni ayarı okuyanın ardından runner'ı
// eski ayarla başlatabilir (ikincisi "zaten çalışıyor" hatası alırdı).
//
// Bitince kontrol noktalarının iş listesi sürümü artar (JobsChanged): uzun
// yoklamada bekleyen ajanlar yeni/değişen işi hemen alır.
func (e *Engine) Reload(ctx context.Context, id int64) error {
	defer e.JobsChanged() // kilit bırakıldıktan sonra (defer sırası)
	defer e.lockMonitor(id)()
	e.stop(id)
	m, err := e.store.GetMonitor(ctx, id)
	if err != nil {
		return err
	}
	if !m.Active {
		return nil
	}
	return e.start(m)
}

// Remove monitörün runner'ını durdurur ve bitmesini bekler. Veritabanı
// değişikliği (durdurma, silme) Remove'dan sonra yapılıyorsa çağıran ayrıca
// JobsChanged çağırmalıdır.
func (e *Engine) Remove(id int64) {
	defer e.JobsChanged()
	defer e.lockMonitor(id)()
	e.stop(id)
}

// lockMonitor monitörün kilidini alır; dönen fonksiyon bırakır. Kilitler
// monitör başına bir kez oluşturulur ve silinmez (bekleyen varken silinen
// kilit sıralamayı bozardı; monitör sayısı kadar küçük bir harita).
func (e *Engine) lockMonitor(id int64) func() {
	e.mu.Lock()
	l := e.monLocks[id]
	if l == nil {
		l = &sync.Mutex{}
		e.monLocks[id] = l
	}
	e.mu.Unlock()
	l.Lock()
	return l.Unlock
}

// stop runner'ı durdurur ve bitmesini bekler (monitör kilidi tutulurken).
func (e *Engine) stop(id int64) {
	e.mu.Lock()
	r := e.runners[id]
	delete(e.runners, id)
	e.mu.Unlock()
	if r != nil {
		r.cancel()
		<-r.done
		e.retire(r)
	}
}

// Wait tüm runner'lar durana kadar bekler (kapanışta, ctx iptalinden sonra).
func (e *Engine) Wait() {
	e.mu.Lock()
	rs := make([]*runner, 0, len(e.runners))
	for _, r := range e.runners {
		rs = append(rs, r)
	}
	e.mu.Unlock()
	for _, r := range rs {
		<-r.done
	}
	e.bg.Wait()
}

var (
	ErrPushNotFound = errors.New("push adresi bulunamadı")
	ErrPushPaused   = errors.New("monitör durdurulmuş")
)

// pushRunner token'a ait push monitörünün çalışan runner'ı.
func (e *Engine) pushRunner(ctx context.Context, token string) (*runner, error) {
	m, err := e.store.MonitorByPushToken(ctx, token)
	if errors.Is(err, store.ErrNotFound) || (err == nil && m.Type != check.TypePush) {
		return nil, ErrPushNotFound
	}
	if err != nil {
		return nil, err
	}
	e.mu.Lock()
	r := e.runners[m.ID]
	e.mu.Unlock()
	if r == nil || !m.Active {
		return nil, ErrPushPaused
	}
	// Runner bu arada durdurulduysa (düzenleme/durdurma) sinyal kaybolmasın
	// ve istek kuyruk dolu diye asılı kalmasın: çağırana bildirilir.
	select {
	case <-r.done:
		return nil, ErrPushPaused
	default:
	}
	return r, nil
}

// PushStart /api/push/{token}/start: işin başladığını kaydeder (bellekte;
// runner yeniden kurulsa da korunur). Başlangıç sinyali "sinyal geldi"
// sayılmaz; sonraki bitti/hata sinyalinde çalışma süresi ölçülür, ayarda
// max_runtime_sec varsa süre aşılınca monitör DOWN olur.
func (e *Engine) PushStart(ctx context.Context, token string) error {
	r, err := e.pushRunner(ctx, token)
	if err != nil {
		return err
	}
	e.mu.Lock()
	if e.pushStarts == nil {
		e.pushStarts = map[int64]time.Time{}
	}
	e.pushStarts[r.m.ID] = e.now()
	e.mu.Unlock()
	select {
	case r.startCh <- struct{}{}:
	default: // zaten bekleyen bir dürtme var
	}
	return nil
}

// pushStarted monitörün kayıtlı başlangıç zamanı (yoksa sıfır).
func (e *Engine) pushStarted(id int64) time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	return e.pushStarts[id]
}

// takePushStart başlangıç kaydını siler ve döndürür (yoksa sıfır).
func (e *Engine) takePushStart(id int64) time.Time {
	e.mu.Lock()
	defer e.mu.Unlock()
	t := e.pushStarts[id]
	delete(e.pushStarts, id)
	return t
}

// Push /api/push/{token} çağrısını ilgili runner'a iletir. Önce /start
// geldiyse ve ping verilmediyse çalışma süresi ping (ms) olarak yazılır.
func (e *Engine) Push(ctx context.Context, token string, up bool, msg string, pingMs int64) error {
	return e.PushOutput(ctx, token, up, msg, pingMs, nil)
}

// PushOutput Push ile aynı; out doluysa (POST gövdesi, ÜRÜN-57) izleyicinin
// son çıktısı olarak saklanır, down sinyalinde olay kaydına da girer.
func (e *Engine) PushOutput(ctx context.Context, token string, up bool, msg string, pingMs int64, out *store.PushOutput) error {
	r, err := e.pushRunner(ctx, token)
	if err != nil {
		return err
	}
	if st := e.takePushStart(r.m.ID); !st.IsZero() {
		run := e.now().Sub(st)
		if run < 0 {
			run = 0
		}
		if pingMs < 0 {
			pingMs = run.Milliseconds()
		}
		if msg == "" && up {
			msg = fmt.Sprintf("Push alındı, çalışma süresi %d sn", int64(run.Round(time.Second)/time.Second))
		}
	}
	if msg == "" {
		msg = "Push alındı"
		if !up {
			msg = "Push: hata bildirildi"
		}
	}
	if up {
		body := ""
		if out != nil {
			body = out.Body
		}
		if ok, why := check.PushBodyVerdict(r.m.Config, body, out != nil); !ok {
			up, msg = false, why
		}
	}
	res := check.Result{Up: up, PingMs: pingMs, Message: msg}
	if out != nil {
		out.Time, out.Up = e.now().Unix(), up
		if err := e.store.SavePushOutput(ctx, r.m.ID, *out); err != nil {
			e.log.Warn("push çıktısı yazılamadı", "monitör", r.m.ID, "hata", err)
		}
		if !up {
			res.Detail = &check.Detail{Kind: check.TypePush, Body: out.Body, BodySize: out.Size, BodyTruncated: out.Truncated}
		}
	}
	select {
	case r.pushCh <- res:
		return nil
	case <-r.done:
		return ErrPushPaused
	case <-ctx.Done():
		return ctx.Err()
	}
}

// MonitorURL arayüzdeki monitör sayfasının adresi.
func (e *Engine) MonitorURL(id int64) string {
	if e.cfg.BaseURL == "" {
		return ""
	}
	return e.cfg.BaseURL + "/#/monitors/" + strconv.FormatInt(id, 10)
}

// Target monitörün hedef açıklaması (liste ve bildirimler için).
func Target(m store.Monitor) string {
	if c, ok := check.Get(m.Type); ok {
		return c.Target(m.Config)
	}
	return ""
}

// start monitörün runner'ını başlatır; çalışan bir runner varsa önce onu
// durdurur (yeni ayar geçerli olsun). Çağıran monitör kilidini tutar.
func (e *Engine) start(m store.Monitor) error {
	checker, ok := check.Get(m.Type)
	if !ok {
		return fmt.Errorf("bilinmeyen monitör tipi: %s", m.Type)
	}
	e.stop(m.ID)
	// Veritabanı okumaları (konum ayarı, açık olay) küresel kilit dışında:
	// açılış/Reload sırasında ProbeResults, Push ve LocationStatuses bloklanmasın.
	locs := e.loadLocations(m)
	e.mu.Lock()
	ectx := e.ctx
	e.mu.Unlock()
	if ectx == nil {
		return errors.New("motor başlatılmadı")
	}
	ctx, cancel := context.WithCancel(ectx)
	ctx = check.WithStatusSource(ctx, e.monitorStatuses) // grup monitörleri alt monitörleri okur
	r := &runner{
		e: e, m: m, checker: checker, cancel: cancel,
		done:    make(chan struct{}),
		pushCh:  make(chan check.Result, 8),
		startCh: make(chan struct{}, 1),
		incCh:   make(chan incomingReq),
		locs:    locs,
		plan:    schedule.Planner{PhaseMs: schedule.PhaseMs(m.ID)},
	}
	r.confirmed = r.initialConfirmed(ctx)
	e.mu.Lock()
	defer e.mu.Unlock()
	if old := e.runners[m.ID]; old != nil {
		cancel()
		return fmt.Errorf("monitör %d zaten çalışıyor", m.ID) // monitör kilidi tutulduğu sürece olmaz
	}
	if locs != nil {
		e.adoptLocations(m, locs)
		e.adoptEarly(m.ID, locs)
	} else {
		delete(e.early, m.ID)
	}
	e.runners[m.ID] = r
	go r.loop(ctx)
	return nil
}

// jitter kontrollerin aynı ana yığılmasını önlemek için ilk kontrolü kaydırır.
func (e *Engine) jitter(interval time.Duration) time.Duration {
	max := min(interval, 10*e.cfg.Unit)
	if max <= 0 {
		return 0
	}
	return time.Duration(rand.Int64N(int64(max)))
}
