// Package probe uzak kontrol noktası (ajan) istemcisidir: aynı ikili başka bir
// sunucuda "uptime probe" olarak çalışır, ana sunucudan kendisine atanan
// monitörleri (iş listesi) alır, kontrolleri internal/check ile kendisi yapar
// ve sonuçları toplu halde ana sunucuya gönderir. Ana sunucu istediğinde
// (metrics_interval > 0) bulunduğu sunucunun ölçümlerini de (CPU, RAM, disk,
// ağ, Docker; internal/metrics) bu aralıkla gönderir.
//
// Protokol (HTTPS + JSON, Authorization: Bearer upr_…):
//
//	GET  /api/probe/jobs?since=N → {"probe": {...}, "poll_after": 1, "version": N, "metrics_interval": 60, "server_time": ms, "jobs": [{..., "phase_ms": N}], "update": {...}}
//	POST /api/probe/results  ← {"sent_at": ms, "results": [{monitor_id, time, up, ping_ms, message, cert_not_after, cert_issuer, detail}]}
//	POST /api/probe/metrics  ← metrics.Sample: {"time": ms, "host": {...}, "stats": {...}} veya {"time": ms, "unavailable": "neden"}
//	POST /api/probe/update   ← agentupdate.Report: {"status": "started|failed|rolled_back", "version": "1.3.1", "error": "..."}
//	GET  /api/probe/binary?os=&arch= → ajan programı (güncelleme; imzalı bildirimle doğrulanır)
//	POST <eklenti yolu>           ← eklenti olayı (Pro: betik; iş listesinde "script_jobs")
//
// Her istek X-Probe-Version (çalışan sürüm) ve X-Probe-Platform ("linux/amd64";
// güncelleme ajan tarafında kapalıysa ";off" ya da ";readonly" sonekiyle)
// başlıklarını taşır.
//
// Kendini güncelleme (internal/agentupdate): iş listesi yanıtındaki "update"
// teklifi (sürüm, platform, SHA-256 ve projenin anahtarıyla Ed25519 imza)
// gömülü açık anahtarla doğrulanır; sürüm yeniyse program panelden indirilir,
// özeti ve imzası denetlenir, çalışan program atomik olarak değiştirilir ve
// Run agentupdate.ErrRestart ile döner (süreç agentupdate.ExitCode ile çıkar,
// gözetmen yeni programla başlatır). Panele güvenilmez: imzasız, başka anahtarla
// imzalı, özeti tutmayan ya da daha eski bir program asla kurulmaz.
//
// İş listesi uzun yoklamayla alınır: ajan son aldığı listenin sürümünü
// (?since=) gönderir; liste değişmediyse sunucu isteği en fazla ~20 sn bekletir
// ve bir değişiklik olunca hemen yanıtlar. Böylece yeni monitör ajana ~1 sn
// içinde ulaşır. Sürüm döndürmeyen (eski) sunucuda poll_after aralığıyla
// yoklanır.
//
// Ana sunucuya ulaşılamazsa istekler artan beklemeyle tekrarlanır; bu sırada
// kontroller sürer ve sonuçlar sınırlı bir tamponda bekletilir (dolunca en
// eskisi düşer). Metrik örnekleri biriktirilmez: gönderilemeyen örneğin
// yerine bir sonraki aralıkta yenisi gönderilir.
package probe

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"math/rand/v2"
	"net"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kadirsungurlu/bekci/internal/agentupdate"
	"github.com/kadirsungurlu/bekci/internal/check"
	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/schedule"
)

// Config istemci ayarları. Sıfır değerli alanlar varsayılanla doldurulur.
type Config struct {
	Server        string           // ana sunucu adresi, ör. https://bekci.alanadi.com
	Token         string           // kontrol noktası token'ı (upr_…)
	Version       string           // sunucuya bildirilen sürüm
	Unit          time.Duration    // aralık birimi; üretimde saniye, testlerde daha kısa
	FlushEvery    time.Duration    // sonuç gönderme sıklığı (varsayılan 5 birim)
	MaxConcurrent int              // aynı anda en fazla kontrol (varsayılan 20)
	MaxBuffer     int              // gönderilemeyen en fazla sonuç (varsayılan 5000)
	BatchSize     int              // tek istekteki en fazla sonuç (varsayılan 200)
	MaxBackoff    time.Duration    // tekrar denemeler arası en uzun bekleme (varsayılan 60 birim)
	NoMetrics     bool             // sunucu metrikleri hiç toplanmaz (METRICS=0), ana sunucu istese de
	NoInventory   bool             // sunucu envanteri hiç toplanmaz (INVENTORY=0), ana sunucu istese de
	NoSecurity    bool             // güvenlik raporu (güncellemeler, yeniden başlatma) hiç toplanmaz (SECURITY=0)
	AllowInsecure bool             // true değilse http:// ana sunucu reddedilir (yalnızca PROBE_ALLOW_INSECURE=1)
	Metrics       MetricsCollector // varsayılan metrics.NewCollector
	HTTPClient    *http.Client
	// StateDir ajanın kalıcı durum dizini (PROBE_STATE_DIR): ana sunucunun son
	// bilinen IP'leri burada saklanır (bkz. dnscache.go). Boşsa yalnızca bellekte.
	// HTTPClient verilmişse kullanılmaz.
	StateDir string
	Log      *slog.Logger
	// Updater kendini güncelleme (agentupdate.New); nil: "update" teklifleri yok
	// sayılır ve platform başlığı gönderilmez (ajan güncelleme desteklemez gibi görünür).
	Updater *agentupdate.Updater
	// UpdateReport açılışta Updater.Startup'ın verdiği, panele iletilecek
	// durum (önceki güncelleme geri alındı vb.); ilk başarılı yoklamadan sonra gönderilir.
	UpdateReport *agentupdate.Report
	// Extension isteğe bağlı ajan eklentisi (Pro: betik yürütücü); nil = yok (başlık da gitmez).
	// Varsayılan kapalıdır, açma yalnız sunucuda yerel komutla olur.
	Extension AgentExtension
	// Checks özel metrik eklentisi zamanlayıcısı (730 §B, iş 739; açık derlemede
	// de vardır). nil: yok. İş listesindeki `checks` alanı Handle'a gider;
	// alan yoksa (eski panel) hiçbir eklenti çalışmaz.
	Checks CheckRunner

	// Mesh kancaları (heartbeat.go); hepsi isteğe bağlı.
	// MeshSource kalp atışına eklenen eş ölçümleri ve dinleme portu (nil: yok).
	MeshSource MeshSource
	// OnMeshPeers eş listesi sürümü değişince yeni liste ile çağrılır.
	OnMeshPeers func(MeshPeersResponse)
	// OnMeshTiming her başarılı kalp atışında panelin bildirdiği zamanlamayla çağrılır.
	OnMeshTiming func(MeshTiming)
	// HeartbeatRetry panel kalp atışını tanımıyorsa (404, eski panel) yeniden
	// deneme aralığı (varsayılan 300 birim).
	HeartbeatRetry time.Duration

	// OOB hat yedeği (uplink.go). OOBIface OOB IP'sinin arayüzünü elle verir
	// (PROBE_OOB_IFACE; boş: IP'ye göre bulunur). OOBMinStay OOB'ye geçtikten
	// sonra ana hatta dönüş denemesinden önceki en kısa süre (vars. 300 birim).
	// HTTPClient verilmişse hat geçişi yapılmaz.
	OOBIface   string
	OOBMinStay time.Duration
}

// MetricsCollector sunucu ölçümlerini toplar (metrics.Collector; testlerde sahtesi).
// Collect ilk çağrıda (ve Reset sonrası) yalnızca sayaçları hazırlar, false döner.
type MetricsCollector interface {
	Collect(ctx context.Context) (metrics.Sample, bool)
	Reset()
}

// minMetricsInterval ana sunucu daha kısa bir aralık istese de örnekler en az
// bu kadar birim arayla alınır (Docker istatistikleri her örnekte sorgulanır).
const minMetricsInterval = 5

// Job ana sunucudan gelen iş: bir monitörün kontrol ayarı. Süreler birim
// (saniye) cinsinden.
type Job struct {
	ID            int64           `json:"id"`
	Name          string          `json:"name"`
	Type          string          `json:"type"`
	Interval      int             `json:"interval"`
	RetryInterval int             `json:"retry_interval"`
	Timeout       int             `json:"timeout"`
	Config        json.RawMessage `json:"config"`
	// PhaseMs kontrol ızgarasındaki kayma (bkz. schedule); yok (eski sunucu):
	// kontroller ana sunucuyla hizalanmaz, kendi aralığında yapılır.
	PhaseMs *int64 `json:"phase_ms,omitempty"`
	// MaxRetries tekrar deneme hakkı; yok (eski sunucu): başarısızken hep
	// tekrar deneme aralığı kullanılır.
	MaxRetries *int `json:"max_retries,omitempty"`
}

// Result ana sunucuya gönderilen tek sonuç. Time unix milisaniye.
type Result struct {
	MonitorID    int64  `json:"monitor_id"`
	Time         int64  `json:"time"`
	Up           bool   `json:"up"`
	PingMs       int64  `json:"ping_ms"`
	Message      string `json:"message"`
	CertNotAfter int64  `json:"cert_not_after,omitempty"`
	CertIssuer   string `json:"cert_issuer,omitempty"`
	// Detail başarısız HTTP kontrolünün isteği ve yanıtı (olay sayfası; maskeli).
	// Eski sunucular bilinmeyen alanı yok sayar.
	Detail *check.Detail `json:"detail,omitempty"`
}

// maxBatchDetail tek partideki ayrıntıların (Detail) toplam boyut sınırı:
// eski sunucuların 1 MB gövde sınırı aşılmasın diye; fazlası o partide atılır.
const maxBatchDetail = 256 << 10

type jobsResponse struct {
	Probe struct {
		ID   int64  `json:"id"`
		Name string `json:"name"`
	} `json:"probe"`
	PollAfter       int    `json:"poll_after"`
	Version         *int64 `json:"version"`          // iş listesi sürümü; yok (eski sunucu) = uzun yoklama yok
	MetricsInterval int    `json:"metrics_interval"` // sn; 0 veya alan yok (eski sunucu) = metrik gönderilmez
	// InventoryInterval envanterin toplanma aralığı (sn); 0 veya alan yok
	// (eski sunucu) = envanter toplanmaz.
	InventoryInterval int `json:"inventory_interval"`
	// SecurityInterval güvenlik raporunun toplanma aralığı (sn); 0 veya alan
	// yok (eski sunucu) = rapor toplanmaz.
	SecurityInterval int        `json:"security_interval"`
	ServerTime       int64      `json:"server_time"` // unix ms; 0 veya alan yok (eski sunucu) = saat farkı bilinmez
	UserAgent        string     `json:"user_agent"`  // kontrol isteklerinin User-Agent'ı; boş (eski sunucu) = ajanın varsayılanı
	Jobs             []Job      `json:"jobs"`
	OOB              *OOBConfig `json:"oob"` // yok (eski sunucu) = OOB ayarı değişmez
	// Update imzalı güncelleme teklifi; yok (eski sunucu, güncel ajan, kapalı) = güncelleme yok.
	Update *agentupdate.Offer `json:"update"`
	// ExtensionJobs eklenti işleri (Pro betik); yok (eski/açık sunucu, kapalı) = hiçbir şey olmaz.
	ExtensionJobs json.RawMessage `json:"script_jobs"`
	// Checks eklenti/denetim listesi (730 B.4); yok (eski panel) = hiçbiri çalışmaz.
	Checks json.RawMessage `json:"checks"`
}

// AgentExtension ajan istemcisine takılan isteğe bağlı eklenti (Pro derlemesinde
// betik yürütücü). Açık derlemede yoktur.
type AgentExtension interface {
	// Headers her isteğe eklentinin yetenek başlıklarını ekler.
	Headers(http.Header)
	// Busy eklenti iş yürütüyor mu (kendi kendine güncelleme bekler).
	Busy() bool
	// Handle iş listesindeki eklenti alanı (boşsa da çağrılır).
	Handle(json.RawMessage)
	SetPanelSecure(bool)
	// Run eklenti döngüsü; post panele JSON gönderir (yol, gövde) -> HTTP durumu.
	Run(ctx context.Context, post func(ctx context.Context, path string, body any) (int, error))
}

// CheckRunner eklenti/denetim zamanlayıcısı (eklentiajan.Scheduler).
type CheckRunner interface {
	// Handle iş listesindeki `checks` alanı (yoksa boş; boş = hepsi kapalı).
	Handle(json.RawMessage)
	// Run döngü; post panele JSON gönderir (yol, gövde) -> HTTP durumu.
	Run(ctx context.Context, post func(ctx context.Context, path string, body any) (int, error))
}

// jobsTimeout iş listesi isteğinin en kısa HTTP zaman aşımı: sunucu isteği
// ~20 sn bekletebilir (uzun yoklama), genel 30 sn'lik sınırın rahat üstünde.
const jobsTimeout = 60 * time.Second

// quickStartMax bir iş listesi güncellemesinde en fazla bu kadar yeni iş
// ilk kontrolünü hemen (~1 birim içinde) yapar; daha fazlası (ve ajanın ilk
// listesi) aynı ana yığılmasın diye min(aralık, 10) içine yayılır.
const quickStartMax = 20

// Client bir kontrol noktası.
type Client struct {
	cfg  Config
	base *url.URL
	log  *slog.Logger
	sem  chan struct{}

	mu      sync.Mutex
	buf     []Result
	dropped int // tampon dolduğu için düşen sonuç (son uyarıdan beri)
	tasks   map[int64]*task
	unknown map[string]bool // uyarısı yazılmış bilinmeyen tipler
	reach   map[string]bool // uç nokta başına erişilebilirlik (log tekrarını önler)

	jobsHTTP *http.Client // iş listesi için: zaman aşımı uzun yoklamaya göre (jobsTimeout)
	// Yalnızca jobsLoop goroutine'inde:
	jobsVersion int64 // son alınan iş listesi sürümü (?since=)
	haveJobs    bool  // ilk iş listesi uygulandı mı (sonraki yeni işler hemen başlar)

	// skewMs ana sunucunun saatiyle bu makinenin saati arasındaki fark (ms,
	// sunucu - yerel): kontroller sunucunun saatine göre ızgaraya oturur.
	skewMs atomic.Int64

	flushNow    chan struct{} // yeni işin ilk sonucu: FlushEvery beklenmeden gönder
	metricsIv   chan int      // iş listesindeki son metrics_interval (yalnızca en yenisi bekler)
	inventoryIv chan int      // iş listesindeki son inventory_interval (yalnızca en yenisi bekler)
	securityIv  chan int      // iş listesindeki son security_interval (yalnızca en yenisi bekler)
	metricsBad  int           // son reddedilen metrik gönderiminin durumu (log tekrarını önler; yalnızca metricsLoop)

	// Kendini güncelleme (yalnızca jobsLoop goroutine'inde):
	restart       chan struct{}        // program değişti: döngüler durur, Run ErrRestart döner
	restartOnce   sync.Once            // restart yalnızca bir kez kapanır
	updateReport  *agentupdate.Report  // panele iletilmeyi bekleyen durum
	updateRefused map[string]time.Time // sürüm → yeniden denenebileceği zaman (tekrar denemeyi seyreltir)
	updateFirst   bool                 // ilk başarılı yoklama yapıldı (Confirm çağrıldı)

	hb heartbeatState // kalp atışı (heartbeat.go)
	up *uplink        // OOB hat yedeği (uplink.go)
	ob meshOutbox     // yedek bildirim kuyruğu (meshoutbox.go)
}

type task struct {
	def    []byte // değişiklik tespiti için işin JSON'u
	cancel context.CancelFunc
	done   chan struct{}
}

// ErrUnauthorized token geçersiz (401): kontroller durur, bekleyen sonuçlar atılır.
var ErrUnauthorized = errors.New("token geçersiz")

// ErrForbidden kontrol noktası devre dışı veya başka bir IP'ye kilitli (403):
// kontroller durur ama bekleyen sonuçlar saklanır; yönetici etkinleştirince
// ya da IP kilidini sıfırlayınca gönderilir.
var ErrForbidden = errors.New("kontrol noktası devre dışı veya başka bir IP'ye kilitli")

// newHTTPClient ana sunucuyla konuşan varsayılan istemci. Yönlendirmeler
// izlenmez (yanıt olduğu gibi döner): Authorization: Bearer token'ı başka bir
// adrese (ör. https'ten http'ye düşüren bir yönlendirmeyle açık metin) tekrar
// gönderilmesin. Ana sunucu yönlendirme yapmaz; 3xx beklenmeyen yanıt sayılır.
//
// Yalnızca DialContext değişir (DNS son bilinen IP önbelleği): TLS el sıkışması
// Transport'un kendisinde kalır, SNI ve sertifika doğrulaması URL'deki alan
// adıyla yapılır. Uzun yoklama, sonuç/metrik gönderimi ve güncelleme indirmesi
// bu Transport'u paylaşır.
//
// up verilirse bağlantılar etkin hattan kurulur (uplink.go): ana hat OS
// yönlendirmesi, OOB hattı OOB IP'sine bağlı dialer.
func newHTTPClient(dns *dnsCache, up *uplink) *http.Client {
	tr := http.DefaultTransport.(*http.Transport).Clone()
	base := &net.Dialer{Timeout: 30 * time.Second, KeepAlive: 30 * time.Second}
	tr.DialContext = dns.dialContext(base)
	if up != nil {
		up.primary, up.base, up.tr, up.wrap = tr.DialContext, base, tr, dns.dialContext
		tr.DialContext = up.dial
	}
	return &http.Client{
		Transport: tr,
		Timeout:   30 * time.Second,
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

// New ayarları doğrular.
func New(cfg Config) (*Client, error) {
	u, err := url.Parse(strings.TrimRight(strings.TrimSpace(cfg.Server), "/"))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, errors.New("PROBE_SERVER geçerli bir http(s) adresi olmalı, ör. https://bekci.alanadi.com")
	}
	// http token ve monitör ayarlarını açık metin gönderir; kazara güvensiz
	// kuruluma karşı reddedilir (yalnızca PROBE_ALLOW_INSECURE=1 ile açılır).
	if u.Scheme == "http" && !cfg.AllowInsecure {
		return nil, errors.New("PROBE_SERVER https olmalı; şifrelenmemiş http için PROBE_ALLOW_INSECURE=1 gerekir")
	}
	if !strings.HasPrefix(cfg.Token, "upr_") {
		return nil, errors.New("PROBE_TOKEN geçersiz: upr_ ile başlamalı")
	}
	if cfg.Unit <= 0 {
		cfg.Unit = time.Second
	}
	if cfg.FlushEvery <= 0 {
		cfg.FlushEvery = 5 * cfg.Unit
	}
	if cfg.MaxConcurrent <= 0 {
		cfg.MaxConcurrent = 20
	}
	if cfg.MaxBuffer <= 0 {
		cfg.MaxBuffer = 5000
	}
	if cfg.BatchSize <= 0 || cfg.BatchSize > 500 {
		cfg.BatchSize = 200
	}
	if cfg.MaxBackoff <= 0 {
		cfg.MaxBackoff = 60 * cfg.Unit
	}
	if cfg.HeartbeatRetry <= 0 {
		cfg.HeartbeatRetry = 300 * cfg.Unit
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	if cfg.OOBMinStay <= 0 {
		cfg.OOBMinStay = 300 * cfg.Unit
	}
	up := newUplink(cfg.OOBIface)
	if cfg.HTTPClient == nil {
		cfg.HTTPClient = newHTTPClient(newDNSCache(cfg.StateDir, cfg.Log), up)
	}
	if cfg.Version == "" {
		cfg.Version = "dev"
	}
	if cfg.Metrics == nil && !cfg.NoMetrics {
		cfg.Metrics = metrics.NewCollector(metrics.Options{Log: cfg.Log, StateDir: cfg.StateDir})
	}
	jobsHTTP := cfg.HTTPClient
	if jobsHTTP.Timeout > 0 && jobsHTTP.Timeout < jobsTimeout {
		jc := *jobsHTTP // aynı Transport; yalnızca zaman aşımı farklı
		jc.Timeout = jobsTimeout
		jobsHTTP = &jc
	}
	if cfg.Extension != nil {
		cfg.Extension.SetPanelSecure(u.Scheme == "https" && !cfg.AllowInsecure)
	}
	return &Client{
		cfg: cfg, base: u, log: cfg.Log, sem: make(chan struct{}, cfg.MaxConcurrent),
		tasks: map[int64]*task{}, unknown: map[string]bool{}, reach: map[string]bool{},
		metricsIv: make(chan int, 1), inventoryIv: make(chan int, 1), securityIv: make(chan int, 1), jobsHTTP: jobsHTTP, flushNow: make(chan struct{}, 1),
		restart: make(chan struct{}), updateReport: cfg.UpdateReport, updateRefused: map[string]time.Time{},
		up: up,
	}, nil
}

// Run ctx iptal edilene kadar çalışır. Kapanışta çalışan kontroller durur,
// tampondaki sonuçlar kısa bir süre içinde son kez gönderilmeye çalışılır.
// Program güncellendiyse (bkz. paket açıklaması) agentupdate.ErrRestart döner.
func (c *Client) Run(ctx context.Context) error {
	if c.base.Scheme == "http" {
		c.log.Warn("ana sunucu bağlantısı şifrelenmemiş (http); token ve monitör ayarları açık metin gider, https kullanın")
	}
	c.log.Info("kontrol noktası başladı", "sunucu", c.base.String(), "sürüm", c.cfg.Version)
	// Güncelleme sonrası yeniden başlatma: ctx normal kapanış gibi iptal edilir.
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		select {
		case <-c.restart:
			cancel()
		case <-ctx.Done():
		}
	}()
	var wg sync.WaitGroup
	wg.Add(4)
	go func() { defer wg.Done(); c.uplinkLoop(ctx) }()
	go func() { defer wg.Done(); c.jobsLoop(ctx) }()
	go func() { defer wg.Done(); c.flushLoop(ctx) }()
	go func() { defer wg.Done(); c.heartbeatLoop(ctx) }()
	if c.cfg.Extension != nil {
		wg.Add(1)
		go func() { defer wg.Done(); c.cfg.Extension.Run(ctx, c.postJSON) }()
	}
	if c.cfg.Checks != nil {
		wg.Add(1)
		go func() { defer wg.Done(); c.cfg.Checks.Run(ctx, c.postJSON) }()
	}
	if c.cfg.NoMetrics {
		c.log.Info("sunucu metrikleri bu ajanda kapalı (METRICS=0)")
	} else {
		wg.Add(1)
		go func() { defer wg.Done(); c.metricsLoop(ctx) }()
	}
	if ic, ok := c.cfg.Metrics.(InventoryCollector); ok && !c.cfg.NoMetrics && !c.cfg.NoInventory {
		wg.Add(1)
		go func() { defer wg.Done(); c.inventoryLoop(ctx, ic) }()
	}
	if sc, ok := c.cfg.Metrics.(SecurityCollector); ok && !c.cfg.NoMetrics && !c.cfg.NoSecurity {
		wg.Add(1)
		go func() { defer wg.Done(); c.securityLoop(ctx, sc) }()
	}
	wg.Wait()
	c.stopAll()

	// Son gönderim: kapanış uzamasın diye kısa süreli.
	fctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	for c.pending() > 0 {
		if _, err := c.flushOnce(fctx); err != nil {
			c.log.Warn("kapanışta sonuçlar gönderilemedi", "bekleyen", c.pending(), "hata", err)
			break
		}
	}
	c.log.Info("kontrol noktası durdu")
	select {
	case <-c.restart: // jobsLoop bitti (wg.Wait): kapanış bu goroutine'den önce gerçekleşti
		return agentupdate.ErrRestart
	default:
		return nil
	}
}

// Jobs şu an çalışan işlerin kimlikleri (testler için).
func (c *Client) Jobs() []int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	out := make([]int64, 0, len(c.tasks))
	for id := range c.tasks {
		out = append(out, id)
	}
	return out
}

// İş listesi ---------------------------------------------------------------------------

func (c *Client) jobsLoop(ctx context.Context) {
	backoff := time.Duration(0)
	for {
		wait, err := c.pollJobs(ctx)
		if ctx.Err() != nil {
			return
		}
		switch {
		case errors.Is(err, ErrUnauthorized):
			// Geçersiz token: kontroller hemen durur, bekleyen sonuçlar hiçbir
			// zaman kabul edilmeyeceği için atılır; ara ara yeniden denenir.
			c.stopAll()
			c.clearBuffer()
			c.setMetricsInterval(0)
			c.setInventoryInterval(0)
			c.setSecurityInterval(0)
			c.stopChecks()
			c.jobsVersion, c.haveJobs = 0, false // liste artık uygulanmıyor: sonraki yanıt hemen gelsin
			wait = c.cfg.MaxBackoff
		case errors.Is(err, ErrForbidden):
			// Devre dışı veya IP kilidi: kontroller durur ama tampon korunur
			// (kilit sıfırlanınca/etkinleşince gönderilir); ara ara yeniden denenir.
			c.stopAll()
			c.setMetricsInterval(0)
			c.setInventoryInterval(0)
			c.setSecurityInterval(0)
			c.stopChecks()
			c.jobsVersion, c.haveJobs = 0, false
			wait = c.cfg.MaxBackoff
		case err != nil:
			backoff = c.nextBackoff(backoff)
			wait = backoff
		default:
			backoff = 0
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// pollJobs iş listesini alır ve uygular; bir sonraki yoklamaya kadar beklenecek süreyi döner.
func (c *Client) pollJobs(ctx context.Context) (time.Duration, error) {
	var resp jobsResponse
	// since her zaman gönderilir (ilk istekte 0): sunucu elimizdeki listenin
	// güncel olup olmadığını tahmin etmek zorunda kalmaz. Eski sunucu yok sayar.
	path := "/api/probe/jobs?since=" + strconv.FormatInt(c.jobsVersion, 10)
	status, _, err := c.do(ctx, c.jobsHTTP, http.MethodGet, path, nil, &resp)
	if err != nil {
		c.unreachable("jobs", err)
		return 0, err
	}
	switch status {
	case http.StatusUnauthorized:
		c.log.Error("ana sunucu token'ı reddetti; kontroller durduruldu, bekleyen sonuçlar atıldı", "durum", status)
		c.reachable("jobs")
		return 0, ErrUnauthorized
	case http.StatusForbidden:
		c.log.Error("ana sunucu isteği reddetti: ajan devre dışı veya başka bir IP'ye kilitli; kontroller durduruldu, bekleyen sonuçlar saklanıyor", "durum", status)
		c.reachable("jobs")
		return 0, ErrForbidden
	}
	if status != http.StatusOK {
		err := fmt.Errorf("beklenmeyen yanıt: %d", status)
		c.unreachable("jobs", err)
		return 0, err
	}
	c.reachable("jobs")
	if ua := resp.UserAgent; ua != "" && len(ua) <= 300 && !strings.ContainsAny(ua, "\r\n") {
		check.SetUserAgent(ua)
	}
	if resp.ServerTime > 0 {
		// Yanıt sunucudan çıktıktan sonra ölçülür: hata tek yönlü gecikme kadar.
		c.skewMs.Store(resp.ServerTime - time.Now().UnixMilli())
	}
	c.apply(ctx, resp.Jobs)
	if c.cfg.Extension != nil {
		c.cfg.Extension.Handle(resp.ExtensionJobs)
	}
	if c.cfg.Checks != nil {
		c.cfg.Checks.Handle(resp.Checks)
	}
	c.setMetricsInterval(resp.MetricsInterval)
	c.setInventoryInterval(resp.InventoryInterval)
	c.setSecurityInterval(resp.SecurityInterval)
	if resp.Version != nil {
		c.jobsVersion = *resp.Version
	} else {
		c.jobsVersion = 0
	}
	c.afterPoll(ctx, resp.Update)
	poll := resp.PollAfter
	if poll <= 0 {
		poll = 30
	}
	return time.Duration(poll) * c.cfg.Unit, nil
}

// apply iş listesini çalışan işlerle eşitler: kaldırılan veya değişen iş
// durdurulur, yeni veya değişen iş başlatılır.
// maxJobs bir ajanda aynı anda en fazla iş; sunucu daha fazlasını gönderse de
// fazlası yok sayılır (bozuk/kötü niyetli sunucuya karşı kaynak koruması).
const maxJobs = 5000

func (c *Client) apply(ctx context.Context, jobs []Job) {
	if len(jobs) > maxJobs {
		c.log.Warn("iş listesi çok uzun, ilk maxJobs alındı", "gelen", len(jobs), "sinir", maxJobs)
		jobs = jobs[:maxJobs]
	}
	want := map[int64]Job{}
	for _, j := range jobs {
		if _, ok := check.Get(j.Type); !ok || j.Type == check.TypePush || j.Type == check.TypeGroup {
			c.mu.Lock()
			first := !c.unknown[j.Type]
			c.unknown[j.Type] = true
			c.mu.Unlock()
			if first {
				c.log.Warn("bu monitör tipi kontrol noktasında çalıştırılamıyor (sürümler farklı olabilir)", "tip", j.Type, "monitor", j.Name)
			}
			continue
		}
		want[j.ID] = j
	}
	var stop []*task
	var start []Job
	c.mu.Lock()
	for id, t := range c.tasks {
		j, ok := want[id]
		if ok {
			def, _ := json.Marshal(j)
			if bytes.Equal(def, t.def) {
				delete(want, id)
				continue
			}
		}
		stop = append(stop, t)
		delete(c.tasks, id)
	}
	for _, j := range want {
		start = append(start, j)
	}
	c.mu.Unlock()

	for _, t := range stop {
		t.cancel()
		<-t.done
	}
	// Sonradan eklenen/değişen az sayıda iş hemen kontrol edilir (yeni monitörün
	// konum sonucu beklemeden görünsün); ilk listede ve toplu değişiklikte ilk
	// kontroller yayılır.
	quick := c.haveJobs && len(start) <= quickStartMax
	c.haveJobs = true
	for _, j := range start {
		def, _ := json.Marshal(j)
		tctx, cancel := context.WithCancel(ctx)
		t := &task{def: def, cancel: cancel, done: make(chan struct{})}
		c.mu.Lock()
		c.tasks[j.ID] = t
		c.mu.Unlock()
		go c.runJob(tctx, j, t.done, c.firstDelay(j, quick), quick)
	}
	if len(stop) > 0 || len(start) > 0 {
		c.log.Info("iş listesi güncellendi", "monitor_sayisi", len(jobs), "baslayan", len(start), "duran", len(stop))
	}
}

func (c *Client) stopAll() {
	c.mu.Lock()
	tasks := c.tasks
	c.tasks = map[int64]*task{}
	c.mu.Unlock()
	for _, t := range tasks {
		t.cancel()
	}
	for _, t := range tasks {
		<-t.done
	}
}

// firstDelay işin ilk kontrolüne kadar bekleme: aynı ana yığılmasın diye
// rastgele kaydırılır; quick ise en fazla 1 birim, değilse min(aralık, 10).
func (c *Client) firstDelay(j Job, quick bool) time.Duration {
	spread := min(time.Duration(max(j.Interval, 1))*c.cfg.Unit, 10*c.cfg.Unit)
	if quick {
		spread = min(spread, c.cfg.Unit)
	}
	return time.Duration(rand.Int64N(int64(spread) + 1))
}

// runJob bir monitörü kendi aralığında kontrol eder. Başarısız kontrolden
// sonra tekrar deneme aralığı kullanılır (hata sayımı ana sunucuda yapılır).
// Hak (MaxRetries) bitince, yani konum ana sunucuda "çalışmıyor" sayılınca,
// normal aralığa dönülür; ana sunucunun kendi kontrolü de böyle yapar.
// Sunucu kontrol ızgarasını bildirdiyse (PhaseMs) ilk kontrolden sonrakiler
// sunucunun saatine göre ızgaraya oturur: ana sunucu ve diğer konumlarla aynı
// anda kontrol edilir.
// quick: sonradan eklenen iş; ilk sonucu beklemeden gönderilir (yeni konumun
// "ilk sonuç bekleniyor" durumu kısa sürsün).
func (c *Client) runJob(ctx context.Context, j Job, done chan struct{}, first time.Duration, quick bool) {
	defer close(done)
	interval := time.Duration(max(j.Interval, 1)) * c.cfg.Unit
	retry := time.Duration(max(j.RetryInterval, 1)) * c.cfg.Unit
	fails := 0 // art arda başarısız kontrol
	var plan *schedule.Planner
	if j.PhaseMs != nil {
		plan = &schedule.Planner{PhaseMs: *j.PhaseMs}
	}
	timer := time.NewTimer(first)
	defer timer.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-timer.C:
		}
		res, ok := c.checkOnce(ctx, j)
		if !ok {
			return // durduruldu: yarım kalan kontrol gönderilmez
		}
		c.add(res)
		if quick {
			quick = false
			select {
			case c.flushNow <- struct{}{}:
			default:
			}
		}
		if res.Up {
			fails = 0
		} else {
			fails++
		}
		every := interval
		if !res.Up && (j.MaxRetries == nil || fails <= *j.MaxRetries) {
			every = retry
		}
		if plan != nil {
			skew := time.Duration(c.skewMs.Load()) * time.Millisecond
			every = plan.Delay(time.Now().Add(skew), every, true)
		}
		timer.Reset(every)
	}
}

func (c *Client) checkOnce(ctx context.Context, j Job) (out Result, ok bool) {
	checker, _ := check.Get(j.Type)
	select {
	case c.sem <- struct{}{}:
	case <-ctx.Done():
		return out, false
	}
	defer func() { <-c.sem }()
	// Timeout birim (sn) cinsinden 1-300 arasına sıkıştırılır: sunucu devasa
	// değer göndererek eşzamanlılık slotunu süresiz tutamaz.
	cctx, cancel := context.WithTimeout(ctx, time.Duration(min(max(j.Timeout, 1), 300))*c.cfg.Unit)
	defer cancel()
	// Zaman kontrolün başlangıcıdır: ızgara anına denk gelir, ana sunucu ve
	// diğer konumlarla aynı saniyeyi gösterir (yanıt süresi eklenmez).
	started := time.Now()
	var res check.Result
	func() {
		defer func() {
			if p := recover(); p != nil {
				c.log.Error("kontrol paniği", "monitor", j.Name, "panik", p)
				res = check.Result{PingMs: -1, Message: "İç hata"}
			}
		}()
		res = checker.Check(cctx, j.Config)
	}()
	if ctx.Err() != nil {
		return out, false
	}
	out = Result{MonitorID: j.ID, Time: started.UnixMilli(), Up: res.Up && !res.Pending, PingMs: res.PingMs, Message: res.Message}
	if res.Cert != nil {
		out.CertNotAfter, out.CertIssuer = res.Cert.NotAfter.Unix(), res.Cert.Issuer
	}
	if !out.Up {
		out.Detail = res.Detail
	}
	c.log.Debug("kontrol", "monitor", j.Name, "çalışıyor", out.Up, "ping", out.PingMs, "mesaj", out.Message)
	return out, true
}

// Sonuç tamponu ve gönderim ---------------------------------------------------------------

func (c *Client) add(r Result) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.buf = append(c.buf, r)
	c.trimLocked()
}

// trimLocked tampon sınırını aşan en eski sonuçları düşürür.
func (c *Client) trimLocked() {
	if over := len(c.buf) - c.cfg.MaxBuffer; over > 0 {
		c.buf = append([]Result(nil), c.buf[over:]...)
		c.dropped += over
	}
}

func (c *Client) pending() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.buf)
}

func (c *Client) clearBuffer() {
	c.mu.Lock()
	c.buf = nil
	c.mu.Unlock()
}

func (c *Client) flushLoop(ctx context.Context) {
	backoff := time.Duration(0)
	wait := c.flushEvery()
	for {
		now := c.flushNow
		if backoff > 0 {
			now = nil // hata sonrası bekleme erken gönderimle kısalmaz
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		case <-now:
		}
		wait = c.flushEvery()
		for c.pending() > 0 && ctx.Err() == nil {
			retryAfter, err := c.flushOnce(ctx)
			if err != nil {
				backoff = max(c.nextBackoff(backoff), retryAfter)
				wait = backoff
				break
			}
			backoff = 0
		}
		c.mu.Lock()
		dropped := c.dropped
		c.dropped = 0
		c.mu.Unlock()
		if dropped > 0 {
			c.log.Warn("sonuç tamponu doldu, en eski sonuçlar atıldı", "atilan", dropped)
		}
	}
}

// flushOnce tamponun başından bir parti gönderir. Geçici hatada (ağ, 5xx,
// 429) ve 403'te (devre dışı / IP kilidi: yönetici düzeltebilir) parti
// tampona geri konur ve hata döner; kalıcı hatada (400, 413, 401) parti atılır.
// Retry-After en fazla MaxBackoff kadar dikkate alınır.
func (c *Client) flushOnce(ctx context.Context) (retryAfter time.Duration, err error) {
	c.mu.Lock()
	n := min(len(c.buf), c.cfg.BatchSize)
	batch := append([]Result(nil), c.buf[:n]...)
	c.buf = c.buf[n:]
	c.mu.Unlock()
	if n == 0 {
		return 0, nil
	}
	requeue := func() {
		c.mu.Lock()
		c.buf = append(batch, c.buf...)
		c.trimLocked()
		c.mu.Unlock()
	}
	body := map[string]any{"sent_at": time.Now().UnixMilli(), "results": limitDetails(batch)}
	var resp struct {
		Accepted int `json:"accepted"`
		Rejected []struct {
			MonitorID int64  `json:"monitor_id"`
			Error     string `json:"error"`
		} `json:"rejected"`
	}
	status, hdr, err := c.callH(ctx, http.MethodPost, "/api/probe/results", body, &resp)
	switch {
	case err != nil:
		requeue()
		c.unreachable("results", err)
		return 0, err
	case status == http.StatusOK:
		c.reachable("results")
		if len(resp.Rejected) > 0 {
			c.log.Warn("bazı sonuçlar reddedildi", "reddedilen", len(resp.Rejected), "ilk_neden", resp.Rejected[0].Error)
		}
		return 0, nil
	case status == http.StatusTooManyRequests || status >= 500:
		requeue()
		err := fmt.Errorf("sunucu yanıtı: %d", status)
		c.unreachable("results", err)
		return c.retryAfter(hdr), err
	case status == http.StatusForbidden:
		requeue()
		c.reachable("results")
		return c.cfg.MaxBackoff, fmt.Errorf("sunucu yanıtı: %d", status)
	default:
		c.reachable("results")
		c.log.Error("sonuçlar kabul edilmedi, parti atıldı", "durum", status, "sonuc_sayisi", len(batch))
		return 0, nil
	}
}

// limitDetails partideki ayrıntıların toplam boyutunu maxBatchDetail ile
// sınırlar; sınırı aşan sonuçlar ayrıntısız gider (tampondakiler değişmez).
func limitDetails(batch []Result) []Result {
	budget := maxBatchDetail
	var out []Result
	for i, r := range batch {
		if r.Detail == nil {
			continue
		}
		b, _ := json.Marshal(r.Detail)
		if len(b) <= budget {
			budget -= len(b)
			continue
		}
		if out == nil {
			out = append([]Result(nil), batch...)
		}
		out[i].Detail = nil
	}
	if out == nil {
		return batch
	}
	return out
}

// Sunucu metrikleri --------------------------------------------------------------------------

// setMetricsInterval metrik döngüsüne yeni aralığı bildirir; henüz alınmamış
// eski değer atılır, döngü yalnızca en yenisini görür.
func (c *Client) setMetricsInterval(n int) {
	if c.cfg.NoMetrics {
		return
	}
	select {
	case <-c.metricsIv:
	default:
	}
	c.metricsIv <- max(n, 0)
}

// metricsLoop ana sunucunun istediği aralıkla örnek alıp gönderir; aralık 0
// iken bekler. Başlarken ilk örnek yalnızca sayaçları hazırlar, ilk gönderim
// kurulumdan sonra çabuk görünsün diye en geç 10 birim sonra yapılır.
// Kontrollerden ve sonuç gönderiminden bağımsız çalışır.
func (c *Client) metricsLoop(ctx context.Context) {
	var interval time.Duration
	timer := time.NewTimer(time.Hour)
	timer.Stop()
	defer timer.Stop()
	lastReason := ""
	var pending []metrics.HostEvent
	for {
		select {
		case <-ctx.Done():
			return
		case n := <-c.metricsIv:
			if n > 0 {
				n = max(n, minMetricsInterval)
			}
			iv := time.Duration(n) * c.cfg.Unit
			if iv == interval {
				continue
			}
			was := interval
			interval = iv
			timer.Stop()
			switch {
			case iv == 0:
				c.log.Info("sunucu metrik gönderimi kapatıldı")
			case was == 0:
				// Uzun aradan sonra hızlar eski sayaçlarla hesaplanmasın.
				c.cfg.Metrics.Reset()
				lastReason, c.metricsBad = "", 0
				c.log.Info("sunucu metrikleri gönderiliyor", "aralik", n)
				timer.Reset(0)
			default:
				c.log.Info("sunucu metrik aralığı değişti", "aralik", n)
				timer.Reset(iv)
			}
		case <-timer.C:
			cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
			s, ok := c.cfg.Metrics.Collect(cctx)
			cancel()
			if ctx.Err() != nil {
				return
			}
			if !ok {
				timer.Reset(min(interval, 10*c.cfg.Unit)) // hazırlık örneği gönderilmez
				continue
			}
			timer.Reset(interval)
			if s.Unavailable != lastReason {
				if s.Unavailable != "" {
					c.log.Warn("sunucu metrikleri toplanamıyor", "neden", s.Unavailable)
				}
				lastReason = s.Unavailable
			}
			// Olaylar ölçüm gibi tek kullanımlık değil: kopuklukta sonraki
			// örnekle gider (panel yinelenenleri eler).
			pending = append(pending, s.Events...)
			if over := len(pending) - metrics.MaxEvents; over > 0 {
				pending = pending[over:]
			}
			s.Events = pending
			if c.sendMetrics(ctx, s) {
				pending = nil
			}
		}
	}
}

// sendMetrics tek örneği gönderir. Gönderilemeyen örnek saklanmaz, bir sonraki
// aralıkta yerine yenisi gider (eski ölçümleri biriktirmenin anlamı yok).
// 401/403'te iş listesi yoklaması da aynı yanıtı alır ve metrikleri durdurur.
// Dönüş: örnek yerine ulaştı ya da tekrar denemek işe yaramaz.
func (c *Client) sendMetrics(ctx context.Context, s metrics.Sample) bool {
	status, err := c.call(ctx, http.MethodPost, "/api/probe/metrics", s, nil)
	switch {
	case err != nil:
		if ctx.Err() == nil {
			c.unreachable("metrics", err)
		}
		return false
	case status >= 200 && status < 300:
		c.reachable("metrics")
		c.metricsBad = 0
		return true
	case status == http.StatusTooManyRequests || status >= 500:
		c.unreachable("metrics", fmt.Errorf("sunucu yanıtı: %d", status))
		return false
	default:
		// 400/413 veya yetki hatası: aynı örneği tekrar göndermek düzeltmez.
		c.reachable("metrics")
		if status != c.metricsBad {
			c.metricsBad = status
			c.log.Warn("metrik örneği kabul edilmedi", "durum", status)
		}
		return true
	}
}

// HTTP ------------------------------------------------------------------------------------

func (c *Client) call(ctx context.Context, method, path string, in, out any) (int, error) {
	status, _, err := c.callH(ctx, method, path, in, out)
	return status, err
}

func (c *Client) callH(ctx context.Context, method, path string, in, out any) (int, http.Header, error) {
	return c.do(ctx, c.cfg.HTTPClient, method, path, in, out)
}

func (c *Client) do(ctx context.Context, hc *http.Client, method, path string, in, out any) (int, http.Header, error) {
	var body io.Reader
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return 0, nil, err
		}
		body = bytes.NewReader(b)
	}
	req, err := http.NewRequestWithContext(ctx, method, c.base.String()+path, body)
	if err != nil {
		return 0, nil, err
	}
	c.setHeaders(req, in != nil)
	rctx, line, done := c.up.request(ctx)
	defer done()
	resp, err := hc.Do(req.WithContext(rctx))
	if err != nil {
		// Taşıma hatası (bağlantı, zaman aşımı) hat sayacına; üst bağlamın
		// iptali (kapanış) ya da hat değişimi sayılmaz.
		if !errors.Is(ctx.Err(), context.Canceled) {
			c.up.observe(line, true)
		}
		return 0, nil, err
	}
	c.up.observe(line, false)
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 32<<20))
	if err != nil {
		return 0, nil, err
	}
	if resp.StatusCode == http.StatusOK && out != nil {
		if err := json.Unmarshal(data, out); err != nil {
			return 0, nil, fmt.Errorf("yanıt çözülemedi: %w", err)
		}
	}
	return resp.StatusCode, resp.Header, nil
}

// setHeaders her isteğin ortak başlıkları: token, sürüm, platform (güncelleme
// desteği), User-Agent.
func (c *Client) setHeaders(req *http.Request, hasBody bool) {
	req.Header.Set("Authorization", "Bearer "+c.cfg.Token)
	req.Header.Set("X-Probe-Version", c.cfg.Version)
	if p := c.cfg.Updater.Platform(); p != "" {
		req.Header.Set("X-Probe-Platform", p)
	}
	req.Header.Set("User-Agent", "uptime-probe/"+c.cfg.Version)
	c.up.headers(req.Header)
	if c.cfg.Extension != nil {
		c.cfg.Extension.Headers(req.Header)
	}
	if hasBody {
		req.Header.Set("Content-Type", "application/json")
	}
}

// stopChecks eklentileri durdurur (geçersiz token, devre dışı ajan).
func (c *Client) stopChecks() {
	if c.cfg.Checks != nil {
		c.cfg.Checks.Handle(nil)
	}
}

// postJSON eklenti olayını panele iletir (eski panel 404 döner, olay eklentinin
// kuyruğunda bekler).
func (c *Client) postJSON(ctx context.Context, path string, body any) (int, error) {
	return c.call(ctx, http.MethodPost, path, body, nil)
}

// retryAfter Retry-After başlığındaki saniye; bozuk/negatifse 0, en fazla
// MaxBackoff (sunucu çok uzun bir süre isteyerek ajanı saatlerce susturamaz).
func (c *Client) retryAfter(hdr http.Header) time.Duration {
	secs, err := strconv.Atoi(strings.TrimSpace(hdr.Get("Retry-After")))
	if err != nil || secs <= 0 {
		return 0
	}
	if secs > int(c.cfg.MaxBackoff/time.Second) {
		return c.cfg.MaxBackoff
	}
	return time.Duration(secs) * time.Second
}

func (c *Client) nextBackoff(cur time.Duration) time.Duration {
	if cur <= 0 {
		return min(2*c.cfg.Unit, c.cfg.MaxBackoff)
	}
	return min(2*cur, c.cfg.MaxBackoff)
}

// unreachable/reachable ana sunucuya erişim durumunu yalnızca değiştiğinde loglar.
func (c *Client) unreachable(what string, err error) {
	c.mu.Lock()
	was, known := c.reach[what]
	c.reach[what] = false
	c.mu.Unlock()
	if !known || was {
		c.log.Warn("ana sunucuya ulaşılamıyor, tekrar denenecek", "istek", what, "hata", err)
	}
}

func (c *Client) reachable(what string) {
	c.mu.Lock()
	was, known := c.reach[what]
	c.reach[what] = true
	c.mu.Unlock()
	if known && !was {
		c.log.Info("ana sunucuya tekrar ulaşıldı", "istek", what)
	}
}
