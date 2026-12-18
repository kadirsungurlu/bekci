package metrics

import (
	"context"
	"io"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// NoHostReason konteynerde host dizinleri bağlanmadan çalışan ajanın bildirdiği neden.
const NoHostReason = "Ajan konteyner içinde çalışıyor ama sunucunun /proc ve /sys dizinleri bağlanmamış; kurulum komutunu güncelleyin"

// Options toplayıcı ayarları. Sıfır değerli alanlar varsayılanla doldurulur;
// fonksiyon alanları testlerde sahte ortam vermek içindir.
type Options struct {
	Getenv        func(string) string // varsayılan os.Getenv (HOST_PROC, HOST_ROOT, DOCKER_HOST…)
	InContainer   func() bool         // varsayılan DetectContainer
	DockerSocket  string              // "" → DOCKER_HOST veya /var/run/docker.sock; "-" → Docker kapalı
	DockerTimeout time.Duration       // Docker sorgularının toplam süresi (varsayılan 5 sn)
	Now           func() time.Time
	StateDir      string // güvenlik raporu durumu (uptime.sec.json); "" yalnız bellekte
	Log           *slog.Logger
}

// Collector sunucunun ölçümlerini toplar. Hızlar (CPU, disk G/Ç, ağ,
// konteyner CPU/ağ) ardışık iki Collect çağrısındaki kümülatif sayaçların
// farkıdır; bu yüzden ilk çağrı yalnızca sayaçları hazırlar.
type Collector struct {
	opts   Options
	src    source
	docker *dockerClient
	reason string // boş değilse metrik toplanamıyor (host görünmüyor vb.)

	mu        sync.Mutex
	host      Host
	hostAt    time.Time
	prev      *counters
	prevCont  map[string]contCounters
	dockerErr string    // son Docker hatası (log tekrarını önler)
	swarmNext time.Time // Swarm servisleri en erken bu anda yeniden sorulur (ÜRÜN-163)
	dockerOK  bool
	seenRW    map[string]bool // bu ajan çalışırken yazılabilir görülen bölümler (ÜRÜN-134)

	tlsMu    sync.Mutex
	tlsCache map[string]tlsCached // envanter: port başına son TLS sonucu

	sec  secCache     // güvenlik: bekleyen güncellemeler önbelleği (security_collect.go)
	auth secAuthState // güvenlik: SSH giriş farkı ve günlük konumu (security_auth.go)
}

// source işletim sisteminden ham değerleri okur (Linux'ta gopsutil ve
// /proc, /sys dosyaları); testlerde sahtesi kullanılır.
type source interface {
	hostInfo(ctx context.Context) (Host, error) // Docker alanı hariç
	cpuTimes(ctx context.Context) (total, busy float64, err error)
	load(ctx context.Context) (l1, l5, l15 float64, err error)
	memory(ctx context.Context) (memStat, error)
	mounts(ctx context.Context) ([]mount, error)              // host yollarıyla bağlama listesi
	usage(m mount) diskUsage                                  // ok=false: bölüm görünmüyor
	diskIO(ctx context.Context) (map[string]ioCounter, error) // aygıt → okunan/yazılan bayt
	netIO(ctx context.Context) (map[string]ioCounter, error)  // arayüz → alınan/gönderilen bayt
	temps(ctx context.Context) ([]Temp, error)
}

// fstabSource fstab'da yazılabilir tanımlı bağlama noktalarını okuyabilen
// kaynak (Linux, ÜRÜN-134).
type fstabSource interface {
	fstabRW() map[string]bool
}

// raidSource md/ZFS sağlığını okuyabilen kaynak (Linux, ÜRÜN-116).
type raidSource interface {
	raid(ctx context.Context) ([]RaidArray, error)
}

// upsSource UPS durumunu okuyabilen kaynak (ÜRÜN-139).
type upsSource interface {
	ups(ctx context.Context) ([]UPS, error)
}

// lvmSource LVM thin pool doluluğunu okuyabilen kaynak (Linux, ÜRÜN-140).
type lvmSource interface {
	lvmThin(ctx context.Context) ([]LVMThin, error)
}

// cephSource Ceph küme sağlığını okuyabilen kaynak (Linux, ÜRÜN-160).
type cephSource interface {
	ceph(ctx context.Context) (Ceph, error)
}

// wgSource WireGuard eş tazeliğini okuyabilen kaynak (Linux, ÜRÜN-152).
type wgSource interface {
	wireguard(ctx context.Context) ([]WGPeer, error)
}

// ipmiSource BMC sensörlerini okuyabilen kaynak (Linux, ÜRÜN-142).
type ipmiSource interface {
	ipmi(ctx context.Context) ([]IPMISensor, error)
}

// smartSource SMART disk sağlığını okuyabilen kaynak (Linux, ÜRÜN-132).
type smartSource interface {
	smart(ctx context.Context) ([]SmartDisk, error)
}

// failedUnitsSource başarısız systemd birimlerini listeleyebilen kaynak
// (Linux). Hata: systemd yok ya da okunamadı; örnekte alan boş kalır.
type failedUnitsSource interface {
	failedUnits(ctx context.Context) ([]string, error)
}

// zombieSource zombi (Z) süreç sayısını sayabilen kaynak (Linux). Yoksa
// örnekte alan boş kalır ve panel zombies kuralını değerlendirmez.
type zombieSource interface {
	zombies() (int, error)
}

// clockSource saatin NTP eşitleme durumunu verir (Linux adjtimex, Windows w32tm).
type clockSource interface {
	clockSync() (unsync bool, errMs float64, err error)
}

// psiSource /proc/pressure baskı yüzdelerini verir (Linux, ÜRÜN-117).
// Dosyası olmayan kaynak için ok=false; alan boş kalır.
type psiSource interface {
	psi() (cpu, mem, io float64, cpuOK, memOK, ioOK bool)
}

// cpuSplitSource son cpuTimes okumasındaki iowait ve steal sürelerini verir
// (Linux). Kaynak bunu sağlamazsa Stats.IOWait/Steal boş kalır.
type cpuSplitSource interface {
	cpuSplit() (iowait, steal float64, ok bool)
}

// ioFilter G/Ç anahtarlarını kendisi süzen kaynak (Windows: diskler sürücü
// harfi, ağ arayüzleri kaynakta süzülür). Yoksa Linux aygıt/arayüz adlarına
// göre süzülür (isPhysicalDisk, isVirtualNet).
type ioFilter interface {
	keepDisk(name string) bool
	keepNet(name string) bool
}

type memStat struct {
	Total, Available, Free, Buffers, Cached, SReclaimable uint64
	SwapTotal, SwapFree                                   uint64
}

// eventSource anlık olay üreten kaynak (Linux: OOM). Windows'ta yoktur.
type eventSource interface {
	hostEvents(now time.Time) []HostEvent
}

// ioCounter iki kümülatif sayaç: disklerde okunan/yazılan, ağda alınan/gönderilen bayt.
// Ağda ayrıca E (giriş+çıkış hata) ve D (giriş+çıkış düşürülen paket);
// ED bu iki sayacın okunabildiğini söyler (ÜRÜN-115).
// Diskte ayrıca T (io_ticks ms), W (okuma+yazma süresi ms) ve N (tamamlanan
// okuma+yazma); TW bunların okunabildiğini söyler (ÜRÜN-124).
type ioCounter struct {
	A, B, E, D uint64
	ED         bool
	T, W, N    uint64
	TW         bool
}

type counters struct {
	at       time.Time
	cpuOK    bool
	cpuTotal float64
	cpuBusy  float64
	iowait   float64
	steal    float64
	splitOK  bool
	tcpOK    bool
	tcpOut   uint64
	tcpRe    uint64
	swOK     bool
	swIn     uint64
	swOut    uint64
	disk     map[string]ioCounter
	net      map[string]ioCounter
	procs    map[int32]procTick
}

// NewCollector gerçek sistemi okuyan toplayıcı. Host görünmüyorsa (konteynerde
// HOST_PROC yok) veya işletim sistemi desteklenmiyorsa Collect yalnızca
// Unavailable nedeni döner. Windows'ta konteyner tespiti yapılmaz ve Docker
// istatistikleri toplanmaz.
func NewCollector(o Options) *Collector {
	o = o.withDefaults()
	src, reason := newSystemSource(o.Getenv)
	if reason == "" && runtime.GOOS == "linux" {
		reason = visibility(o.Getenv, o.InContainer(), fileExists)
	}
	if runtime.GOOS == "windows" && o.DockerSocket == "" {
		o.DockerSocket = "-"
	}
	return newCollector(o, src, reason)
}

func newCollector(o Options, src source, reason string) *Collector {
	o = o.withDefaults()
	return &Collector{opts: o, src: src, reason: reason, docker: newDockerClient(dockerEndpoint(o))}
}

func (o Options) withDefaults() Options {
	if o.Getenv == nil {
		o.Getenv = os.Getenv
	}
	if o.InContainer == nil {
		o.InContainer = DetectContainer
	}
	if o.DockerTimeout <= 0 {
		o.DockerTimeout = 5 * time.Second
	}
	if o.Now == nil {
		o.Now = time.Now
	}
	if o.Log == nil {
		o.Log = slog.New(slog.NewTextHandler(io.Discard, nil))
	}
	return o
}

// Unavailable metrik toplanamıyorsa nedeni ("" ise toplanabiliyor).
func (c *Collector) Unavailable() string { return c.reason }

// Reset önceki sayaçları unutur; sonraki Collect yeniden hazırlık örneği olur
// (ör. metrik gönderimi uzun süre kapalı kaldıktan sonra).
func (c *Collector) Reset() {
	c.mu.Lock()
	c.prev, c.prevCont = nil, nil
	c.mu.Unlock()
}

// Collect bir örnek alır. İlk çağrıda (veya Reset sonrası) sayaçları hazırlar
// ve false döner; bu örnek gönderilmez. Toplanamıyorsa Unavailable dolu örnek
// ve true döner. Tek tek okunamayan değerler (ör. sıcaklık) boş kalır.
func (c *Collector) Collect(ctx context.Context) (Sample, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	now := c.opts.Now()
	s := Sample{Time: now.UnixMilli()}
	if c.reason != "" {
		s.Unavailable = c.reason
		return s, true
	}

	host := c.hostInfo(ctx, now)
	st := &Stats{MemTotal: host.MemTotal}
	cur := &counters{at: now}
	if total, busy, err := c.src.cpuTimes(ctx); err == nil {
		cur.cpuOK, cur.cpuTotal, cur.cpuBusy = true, total, busy
		if cs, ok := c.src.(cpuSplitSource); ok {
			cur.iowait, cur.steal, cur.splitOK = cs.cpuSplit()
		}
	}
	if l1, l5, l15, err := c.src.load(ctx); err == nil {
		st.Load1, st.Load5, st.Load15 = round2(l1), round2(l5), round2(l15)
	}
	if m, err := c.src.memory(ctx); err == nil {
		fillMemory(st, m)
		host.MemTotal = m.Total
	}
	if host.BootTime > 0 {
		st.Uptime = max(now.Unix()-host.BootTime, 0)
	}
	if ms, err := c.src.mounts(ctx); err == nil {
		st.Disks = selectDisks(ms, c.src.usage)
		if f, ok := c.src.(fstabSource); ok {
			ro := c.roMounts(st.Disks, f.fstabRW())
			st.RoMounts = &ro
		}
	}
	keepDisk, keepNet := isPhysicalDisk, func(n string) bool { return !isVirtualNet(n) }
	if f, ok := c.src.(ioFilter); ok {
		keepDisk, keepNet = f.keepDisk, f.keepNet
	}
	if io, err := c.src.diskIO(ctx); err == nil {
		cur.disk = filterKeys(io, keepDisk)
	}
	if io, err := c.src.netIO(ctx); err == nil {
		cur.net = filterKeys(io, keepNet)
	}
	if ts, err := c.src.temps(ctx); err == nil || len(ts) > 0 {
		st.Temps = filterTemps(ts)
	}
	if z, ok := c.src.(zombieSource); ok {
		if n, err := z.zombies(); err == nil {
			st.Zombies = &n
		}
	}
	if ns, ok := c.src.(netStatSource); ok {
		ct, ctMax, ctOK, out, re, tcpOK := ns.netStat()
		if ctOK {
			n, p := int64(ct), round2(float64(ct)/float64(ctMax)*100)
			st.Conntrack, st.ConntrackPct = &n, &p
		}
		cur.tcpOK, cur.tcpOut, cur.tcpRe = tcpOK, out, re
	}
	if ts, ok := c.src.(tcpStateSource); ok {
		estab, tw, eOK, twOK := ts.tcpStates()
		if eOK {
			n := int64(min(estab, 1<<62))
			st.TCPEstab = &n
		}
		if twOK {
			n := int64(min(tw, 1<<62))
			st.TCPTimeWait = &n
		}
	}
	if fs, ok := c.src.(fdSwapSource); ok {
		used, fdMax, fdOK, in, out, swOK := fs.fdSwap()
		if fdOK {
			n, p := int64(min(used, 1<<62)), round2(float64(used)/float64(fdMax)*100)
			st.FDUsed, st.FDPct = &n, &p
		}
		cur.swOK, cur.swIn, cur.swOut = swOK, in, out
	}
	if ps, ok := c.src.(psiSource); ok {
		cpu, mem, io, cOK, mOK, iOK := ps.psi()
		if cOK {
			st.PSICPU = &cpu
		}
		if mOK {
			st.PSIMem = &mem
		}
		if iOK {
			st.PSIIO = &io
		}
	}
	if cs, ok := c.src.(clockSource); ok {
		if u, e, err := cs.clockSync(); err == nil {
			st.ClockUnsync, st.ClockErrMs = &u, &e
		}
	}
	if f, ok := c.src.(failedUnitsSource); ok {
		if u, err := f.failedUnits(ctx); err == nil {
			st.FailedUnits = &u
		}
	}
	if ls, ok := c.src.(linkSource); ok {
		if l, err := ls.links(); err == nil {
			st.NetLinks = &l
		}
	}
	if r, ok := c.src.(raidSource); ok {
		if l, err := r.raid(ctx); err == nil {
			st.Raid = &l
		}
	}
	if r, ok := c.src.(lvmSource); ok {
		if l, err := r.lvmThin(ctx); err == nil {
			st.LVMThin = &l
		}
	}
	if r, ok := c.src.(cephSource); ok {
		if v, err := r.ceph(ctx); err == nil {
			st.Ceph = &v
		}
	}
	if r, ok := c.src.(wgSource); ok {
		if l, err := r.wireguard(ctx); err == nil {
			st.WireGuard = &l
		}
	}
	if r, ok := c.src.(ipmiSource); ok {
		if l, err := r.ipmi(ctx); err == nil {
			st.IPMI = &l
		}
	}
	if r, ok := c.src.(smartSource); ok {
		if l, err := r.smart(ctx); err == nil {
			st.Smart = &l
		}
	}
	if r, ok := c.src.(upsSource); ok {
		if l, err := r.ups(ctx); err == nil {
			st.UPS = &l
		}
	}
	if ps, ok := c.src.(procSource); ok {
		if m, err := ps.procTicks(); err == nil {
			cur.procs = m
		}
	}
	st.Containers, host.Docker = c.containers(ctx, host.Threads, host.MemTotal)
	if host.Docker {
		st.Swarm = c.swarmServices(ctx, now)
	}
	if e, ok := c.src.(eventSource); ok {
		s.Events = e.hostEvents(now) // ilk çağrı başlangıç noktasını kurar
	}

	prev := c.prev
	c.prev = cur
	dt := 0.0
	if prev != nil {
		dt = cur.at.Sub(prev.at).Seconds()
	}
	if dt <= 0 {
		return s, false // ilk örnek: yalnızca sayaçlar hazırlandı
	}
	if prev.cpuOK && cur.cpuOK {
		st.CPU = cpuPct(prev.cpuTotal, prev.cpuBusy, cur.cpuTotal, cur.cpuBusy)
		if prev.splitOK && cur.splitOK {
			io := cpuPct(prev.cpuTotal, prev.iowait, cur.cpuTotal, cur.iowait)
			sl := cpuPct(prev.cpuTotal, prev.steal, cur.cpuTotal, cur.steal)
			st.IOWait, st.Steal = &io, &sl
		}
	}
	if prev.tcpOK && cur.tcpOK {
		if p, ok := retransPct(prev.tcpOut, prev.tcpRe, cur.tcpOut, cur.tcpRe); ok {
			st.TCPRetrans = &p
		}
	}
	if prev.swOK && cur.swOK {
		if in, out, ok := swapRates(prev.swIn, prev.swOut, cur.swIn, cur.swOut, dt); ok {
			st.SwapInPS, st.SwapOutPS = &in, &out
		}
	}
	if cur.procs != nil && prev.cpuOK && cur.cpuOK {
		st.Procs = topProcList(prev.procs, cur.procs, cur.cpuTotal-prev.cpuTotal)
	}
	st.DiskReadBps, st.DiskWriteBps = rates(prev.disk, cur.disk, dt)
	st.NetRxBps, st.NetTxBps = rates(prev.net, cur.net, dt)
	st.NetErrPS, st.NetDropPS = errRates(prev.net, cur.net, dt)
	st.DiskBusyPct, st.DiskBusyDev, st.DiskAwaitMs = diskBusy(prev.disk, cur.disk, dt)
	s.Host, s.Stats = &host, st
	return s, true
}

// hostInfo sabit bilgileri 10 dakikada bir yeniler.
func (c *Collector) hostInfo(ctx context.Context, now time.Time) Host {
	if c.hostAt.IsZero() || now.Sub(c.hostAt) >= 10*time.Minute {
		if h, err := c.src.hostInfo(ctx); err == nil || h.Hostname != "" {
			c.host, c.hostAt = h, now
		}
	}
	return c.host
}

// fillMemory RAM değerlerini doldurur. MemUsed = toplam - kullanılabilir
// (procps 4'teki "free" ile aynı "used"); MemCache = tampon + önbellek +
// geri alınabilir slab ("buff/cache"). free'deki buff/cache, geri
// alınamayan kısmı (paylaşımlı bellek, tmpfs) used ile örtüştüğü için
// used + buff/cache + free toplamı aşabilir; cache, grafikte
// used + cache + boş = toplam olacak şekilde toplam - used - boş ile sınırlanır.
func fillMemory(st *Stats, m memStat) {
	st.MemTotal = m.Total
	st.MemUsed = m.Total - min(m.Available, m.Total)
	st.MemCache = min(m.Buffers+m.Cached+m.SReclaimable, m.Total-st.MemUsed-min(m.Free, m.Total-st.MemUsed))
	st.SwapTotal = m.SwapTotal
	st.SwapUsed = m.SwapTotal - min(m.SwapFree, m.SwapTotal)
}

// cpuPct iki okuma arasındaki meşgul süre oranı (%).
func cpuPct(prevTotal, prevBusy, total, busy float64) float64 {
	dt, db := total-prevTotal, busy-prevBusy
	if dt <= 0 || db < 0 {
		return 0
	}
	return round2(min(100*db/dt, 100))
}

// rates iki sayaç kümesinden saniyelik toplam hızı hesaplar. Yalnızca iki
// okumada da olan anahtarlar sayılır; geriye giden sayaç (aygıt yeniden
// oluşturuldu, taşma) o anahtar için atlanır.
func rates(prev, cur map[string]ioCounter, dt float64) (a, b float64) {
	if dt <= 0 {
		return 0, 0
	}
	for k, c := range cur {
		p, ok := prev[k]
		if !ok {
			continue
		}
		if c.A >= p.A {
			a += float64(c.A - p.A)
		}
		if c.B >= p.B {
			b += float64(c.B - p.B)
		}
	}
	return math.Round(a / dt), math.Round(b / dt)
}

// diskBusy disk başına meşguliyetin (io_ticks farkı / geçen süre, en çok
// %100) en yükseğini ve o diskin adını, ayrıca ortalama G/Ç bekleme süresinin
// (okuma+yazma ms farkı / işlem farkı) en kötüsünü verir (ÜRÜN-124). Sayaç
// okunamayan ya da önceki örnekte olmayan disk atlanır; hiçbiri yoksa nil.
// Geri giden sayaç (aygıt yeniden eklendi) o diski bu turda atlar.
func diskBusy(prev, cur map[string]ioCounter, dt float64) (busy *float64, dev string, await *float64) {
	if dt <= 0 {
		return nil, "", nil
	}
	var b, a float64
	seen := false
	for k, c := range cur {
		p, ok := prev[k]
		if !ok || !c.TW || !p.TW || c.T < p.T || c.W < p.W || c.N < p.N {
			continue
		}
		pct := min(float64(c.T-p.T)/(dt*1000)*100, 100)
		if !seen || pct > b || (pct == b && k < dev) {
			b, dev = pct, k
		}
		seen = true
		if n := c.N - p.N; n > 0 {
			a = max(a, float64(c.W-p.W)/float64(n))
		}
	}
	if !seen {
		return nil, "", nil
	}
	b, a = round2(b), round2(a)
	return &b, dev, &a
}

// errRates arayüz başına hata ve düşürme hızının (paket/sn) en kötüsünü
// verir (ÜRÜN-115). Sayaç okunamayan ya da önceki örnekte olmayan arayüz
// atlanır; hiçbiri yoksa nil (bilinmiyor). Geri giden sayaç (arayüz yeniden
// kuruldu) o arayüzü bu turda sıfır sayar.
func errRates(prev, cur map[string]ioCounter, dt float64) (errPS, dropPS *float64) {
	if dt <= 0 {
		return nil, nil
	}
	var e, d float64
	seen := false
	for k, c := range cur {
		p, ok := prev[k]
		if !ok || !c.ED || !p.ED {
			continue
		}
		seen = true
		if c.E >= p.E {
			e = max(e, float64(c.E-p.E)/dt)
		}
		if c.D >= p.D {
			d = max(d, float64(c.D-p.D)/dt)
		}
	}
	if !seen {
		return nil, nil
	}
	e, d = round2(e), round2(d)
	return &e, &d
}

func filterKeys(m map[string]ioCounter, keep func(string) bool) map[string]ioCounter {
	out := make(map[string]ioCounter, len(m))
	for k, v := range m {
		if keep(k) {
			out[k] = v
		}
	}
	return out
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// Host görünürlüğü -------------------------------------------------------------------------

// visibility metrik toplanamıyorsa nedenini döner. Konteynerde çalışan ajan
// host'un /proc'unu (HOST_PROC) görmüyorsa ölçtüğü değerler konteynerin
// kendisine ait olur ve yanıltır; bu durumda hiç toplanmaz.
func visibility(getenv func(string) string, inContainer bool, exists func(string) bool) string {
	hp := getenv("HOST_PROC")
	if hp == "" {
		if inContainer {
			return NoHostReason
		}
		return ""
	}
	if !exists(filepath.Join(hp, "stat")) {
		return "HOST_PROC=" + hp + " altında /proc bulunamadı; sunucunun kök dizini bağlanmamış (-v /:/host:ro), kurulum komutunu kontrol edin"
	}
	return ""
}

// DetectContainer ajanın bir konteyner içinde çalışıp çalışmadığını tahmin eder.
func DetectContainer() bool {
	for _, f := range []string{"/.dockerenv", "/run/.containerenv"} {
		if fileExists(f) {
			return true
		}
	}
	for _, f := range []string{"/proc/1/cgroup", "/proc/self/cgroup"} {
		b, _ := os.ReadFile(f)
		if cgroupInContainer(string(b)) {
			return true
		}
	}
	return false
}

func cgroupInContainer(s string) bool {
	for _, k := range []string{"docker", "containerd", "kubepods", "libpod"} {
		if strings.Contains(s, k) {
			return true
		}
	}
	return false
}

func fileExists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}
