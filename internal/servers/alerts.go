package servers

import (
	"context"
	"fmt"
	"time"

	"github.com/kadirsungurlu/bekci/internal/metrics"
	"github.com/kadirsungurlu/bekci/internal/notify"
	"github.com/kadirsungurlu/bekci/internal/store"
)

// Uyarı metrikleri.
const (
	MetricCPU       = "cpu"       // % (tüm çekirdekler)
	MetricMem       = "mem"       // RAM %
	MetricSwap      = "swap"      // swap %
	MetricDisk      = "disk"      // bölüm doluluğu % (kuralda bölüm yoksa en dolusu)
	MetricLoad      = "load"      // 1 dk yük / mantıksal çekirdek
	MetricTemp      = "temp"      // en sıcak sensör °C
	MetricNet       = "net"       // gelen+giden ağ hızı (Mbit/s)
	MetricOffline   = "offline"   // veri gelmiyor
	MetricContainer = "container" // Docker konteyneri çalışmıyor / yeniden başlıyor (mount = ad; "" = herhangi biri)
	MetricReboot    = "reboot"    // sunucu yeniden başlatıldı (yalnızca bildirim; eşik ve süre yok)
	// Disk eğilimi (en kötü bölüm). Tahmin: eşik gün, küçük değer kötü.
	// Hızlı dolum: eşik puan (%), Minutes pencere.
	MetricDiskForecast = "disk_forecast"
	MetricDiskFast     = "disk_fast"
	// Inode doluluğu % (en dolu bölüm) ve zombi süreç sayısı (730 §D). Eski
	// ajan ve Windows bu alanları göndermez: değer yoksa kural değerlendirilmez.
	MetricInode   = "inode"
	MetricZombies = "zombies"
	// Başarısız systemd birimi sayısı (ÜRÜN-95); mount = ad süzgeci ("" =
	// herhangi biri; * ? içerirse kalıp, yoksa tam ad ya da ad.service).
	MetricFailedUnits = "failed_units"
	// Bozuk RAID dizisi / ZFS havuzu sayısı (ÜRÜN-116, Linux); mount = dizi
	// ya da havuz adı süzgeci ("" = herhangi biri).
	MetricRaid = "raid"
	// SMART sorunlu disk sayısı (ÜRÜN-132, Linux); mount = disk adı süzgeci.
	MetricSmart = "smart"
	// MetricNetLink bağlantısı düşmüş fiziksel arayüz sayısı (ad süzgeci = o
	// arayüz; olayın konusu adlar; ÜRÜN-130, Linux).
	MetricNetLink = "net_link"
	// MetricRoFS salt okunura düşmüş bölüm sayısı (ÜRÜN-134, Linux); mount =
	// bölüm süzgeci ("" = herhangi biri), olayın konusu bölümler.
	MetricRoFS = "ro_fs"
	// CPU G/Ç beklemesi ve steal payı % (ÜRÜN-103, yalnız Linux ajanı).
	MetricIOWait = "iowait"
	MetricSteal  = "steal"
	// Saat eşitlenmemiş (ÜRÜN-104, yalnız Linux ajanı): değer tahmini en
	// büyük saat hatası ms; eşitlenmemişse en az 16000 (çekirdek sınırı).
	MetricClock = "clock"
	// conntrack tablo doluluğu % ve TCP yeniden iletim oranı % (ÜRÜN-110,
	// yalnız Linux ajanı).
	MetricConntrack = "conntrack"
	// bellek ve G/Ç baskısı % (PSI some avg60; ÜRÜN-117, yalnız Linux ajanı).
	MetricPSIMem = "psi_mem"
	MetricPSIIO  = "psi_io"
	// açık dosya tanıtıcısı doluluğu % ve swap giriş+çıkış sayfa/sn
	// (ÜRÜN-118, yalnız Linux ajanı).
	MetricFD         = "fd"
	MetricSwapIO     = "swap_io"
	MetricTCPRetrans = "tcp_retrans"
	// Kurulu ve TIME_WAIT TCP bağlantı sayısı (ÜRÜN-131, yalnız Linux ajanı).
	MetricTCPEstab    = "tcp_estab"
	MetricTCPTimeWait = "tcp_timewait"
	// Ağ arayüzü hata ve düşürülen paket hızı, paket/sn, en kötü arayüz
	// (ÜRÜN-115, Linux + Windows ajanı).
	MetricNetErr  = "net_err"
	MetricNetDrop = "net_drop"
	// Disk meşguliyeti % ve ortalama G/Ç bekleme ms, en kötü fiziksel disk
	// (ÜRÜN-124, yalnız Linux ajanı).
	MetricDiskBusy  = "disk_busy"
	MetricDiskAwait = "disk_await"
	// Konteyner bellek % (mem / mem_limit; sınır yoksa toplam RAM) ve CPU %
	// (tüm host'a göre). Kuraldaki ad (Mount) o konteyner, boşsa en yüklüsü;
	// olayın konusu konteyner adı (ÜRÜN-126).
	MetricContainerMem = "container_mem"
	// MetricContainerHealth Docker healthcheck "unhealthy" olan çalışan
	// konteyner sayısı (ad süzgeci = o konteyner; olayın konusu adlar; ÜRÜN-129).
	MetricContainerHealth = "container_health"
	MetricContainerCPU    = "container_cpu"
	// MetricContainerRestart pencerede konteynerin yeniden başlama sayısı
	// (envanterdeki RestartCount artışları; ad süzgeci = o konteyner, boşsa
	// en çok yeniden başlayan; olayın konusu konteyner adı; ÜRÜN-144).
	MetricContainerRestart = "container_restart"
	// MetricOOM pencerede çekirdeğin bellek yetmeyince öldürdüğü süreç sayısı
	// (süzgeç = süreç adı, boşsa hepsi; olayın konusu en çok öldürülen süreç;
	// ÜRÜN-164).
	MetricOOM = "oom"
)

// clockUnsyncMs eşitlenmemiş saatin kural değeri (çekirdeğin maxerror üst
// sınırı NTP_PHASE_LIMIT = 16 sn); her eşik aşılır.
const clockUnsyncMs = 16000

// Metrics geçerli uyarı metrikleri (arayüzdeki sırayla).
var Metrics = []string{MetricOffline, MetricCPU, MetricIOWait, MetricSteal, MetricMem, MetricDisk, MetricSwap, MetricLoad, MetricTemp, MetricNet, MetricContainer, MetricReboot, MetricDiskForecast, MetricDiskFast, MetricInode, MetricRoFS, MetricKernelErr, MetricOOM, MetricZombies, MetricFailedUnits, MetricRaid, MetricSmart, MetricUPS, MetricLVMThin, MetricIPMI, MetricWGPeer, MetricSwarm, MetricCeph, MetricClock, MetricConntrack, MetricTCPRetrans, MetricTCPEstab, MetricTCPTimeWait, MetricPSIMem, MetricPSIIO, MetricFD, MetricSwapIO, MetricDiskBusy, MetricDiskAwait, MetricContainerMem, MetricContainerCPU, MetricContainerHealth, MetricContainerRestart, MetricPortListen, MetricNetLink, MetricNetErr, MetricNetDrop, MetricSecUpdatesAge,
	MetricRebootRequired, MetricAuthFailed, MetricAVSigAge, MetricAVOff, MetricFirewallOff, MetricWUFailed}

// ValidMetric metriğin geçerli olup olmadığını söyler.
func ValidMetric(m string) bool {
	for _, x := range Metrics {
		if x == m {
			return true
		}
	}
	return false
}

// Thresholdless eşik kullanmayan metrikler (offline, container, reboot ve
// eşiksiz güvenlik kuralları).
func Thresholdless(m string) bool {
	switch m {
	case MetricOffline, MetricContainer, MetricReboot, MetricAVOff, MetricFirewallOff, MetricWUFailed:
		return true
	}
	return false
}

// MinutesUnused süre alanı kullanılmayan kurallar (kayıtta 1).
func MinutesUnused(m string) bool {
	return m == MetricReboot || m == MetricDiskForecast || (SecurityMetric(m) && m != MetricAuthFailed)
}

// ThresholdRange metriğin eşik sınırları (eşiksiz metriklerde 0, 0).
func ThresholdRange(metric string) (lo, hi float64) {
	switch metric {
	case MetricLoad:
		return 0.01, 100
	case MetricTemp:
		return 1, 150
	case MetricNet:
		return 0.1, 1000000 // Mbit/s (0,1 – 1.000.000 = 1 Tbit/s)
	case MetricOffline, MetricContainer, MetricReboot, MetricAVOff, MetricFirewallOff, MetricWUFailed:
		return 0, 0
	case MetricDiskForecast, MetricSecUpdatesAge, MetricRebootRequired, MetricAVSigAge:
		return 1, 365
	case MetricAuthFailed:
		return 1, 1000000
	case MetricZombies:
		return 1, 100000
	case MetricKernelErr, MetricOOM:
		return 1, 100000
	case MetricContainerRestart:
		return 1, 1000
	case MetricPortListen:
		return 1, MaxListenPorts
	case MetricFailedUnits:
		return 1, 1000
	case MetricRaid, MetricSmart, MetricUPS, MetricContainerHealth, MetricNetLink, MetricRoFS:
		return 1, 100
	case MetricClock:
		return 1, clockUnsyncMs
	case MetricTCPRetrans:
		return 0.1, 100
	case MetricTCPEstab, MetricTCPTimeWait:
		return 1, 10000000
	case MetricNetErr, MetricNetDrop:
		return 0.1, 1000000
	case MetricSwapIO:
		return 1, 10000000
	case MetricDiskAwait:
		return 1, 100000
	}
	return 1, 100
}

// DefaultRules ilk örnek geldiğinde kuralı olmayan ajana eklenen kurallar.
// Yeniden başlatma bildirimi varsayılan açıktır (yalnızca bilgi, olay açmaz).
func DefaultRules() []store.ServerAlert {
	return []store.ServerAlert{
		{Metric: MetricOffline, Minutes: 3, Active: true},
		{Metric: MetricCPU, Threshold: 90, Minutes: 10, Active: true},
		{Metric: MetricIOWait, Threshold: 30, Minutes: 10, Active: false},
		{Metric: MetricSteal, Threshold: 20, Minutes: 10, Active: false},
		{Metric: MetricMem, Threshold: 90, Minutes: 10, Active: true},
		{Metric: MetricDisk, Threshold: 85, Minutes: 1, Active: true},
		{Metric: MetricReboot, Minutes: 1, Active: true},
		{Metric: MetricDiskForecast, Threshold: 7, Minutes: 1, Active: true},
		{Metric: MetricDiskFast, Threshold: 5, Minutes: 60, Active: true},
		{Metric: MetricInode, Threshold: 90, Minutes: 5, Active: true},
		{Metric: MetricZombies, Threshold: 50, Minutes: 10, Active: false},
		{Metric: MetricFailedUnits, Threshold: 1, Minutes: 5, Active: true},
		{Metric: MetricRaid, Threshold: 1, Minutes: 2, Active: true},
		{Metric: MetricSmart, Threshold: 1, Minutes: 5, Active: true},
		{Metric: MetricUPS, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricLVMThin, Threshold: 90, Minutes: 5, Active: true},
		{Metric: MetricIPMI, Threshold: 1, Minutes: 2, Active: true},
		{Metric: MetricWGPeer, Threshold: 10, Minutes: 2, Active: false},
		{Metric: MetricSwarm, Threshold: 1, Minutes: 5, Active: true},
		{Metric: MetricCeph, Threshold: 2, Minutes: 5, Active: true},
		{Metric: MetricCeph, Mount: CephOSDDown, Threshold: 1, Minutes: 5, Active: true},
		{Metric: MetricClock, Threshold: 1000, Minutes: 15, Active: true},
		{Metric: MetricConntrack, Threshold: 80, Minutes: 5, Active: false},
		{Metric: MetricTCPRetrans, Threshold: 5, Minutes: 10, Active: false},
		{Metric: MetricPSIMem, Threshold: 10, Minutes: 10, Active: false},
		{Metric: MetricPSIIO, Threshold: 20, Minutes: 10, Active: false},
		{Metric: MetricFD, Threshold: 80, Minutes: 5, Active: false},
		{Metric: MetricSwapIO, Threshold: 1000, Minutes: 10, Active: false},
		{Metric: MetricTCPEstab, Threshold: 20000, Minutes: 10, Active: false},
		{Metric: MetricTCPTimeWait, Threshold: 30000, Minutes: 10, Active: false},
		{Metric: MetricDiskBusy, Threshold: 90, Minutes: 10, Active: false},
		{Metric: MetricDiskAwait, Threshold: 100, Minutes: 10, Active: false},
		{Metric: MetricContainerMem, Threshold: 90, Minutes: 5, Active: false},
		{Metric: MetricContainerCPU, Threshold: 90, Minutes: 10, Active: false},
		{Metric: MetricContainerHealth, Threshold: 1, Minutes: 3, Active: true},
		{Metric: MetricContainerRestart, Threshold: 3, Minutes: 15, Active: true},
		{Metric: MetricOOM, Threshold: 1, Minutes: 10, Active: true},
		{Metric: MetricNetLink, Threshold: 1, Minutes: 2, Active: false},
		{Metric: MetricRoFS, Threshold: 1, Minutes: 1, Active: true},
		{Metric: MetricKernelErr, Threshold: 1, Minutes: 10, Active: true},
		{Metric: MetricKernelErr, Mount: "hung_task,segfault", Threshold: 1, Minutes: 10, Active: false},
		{Metric: MetricNetErr, Threshold: 10, Minutes: 5, Active: false},
		{Metric: MetricNetDrop, Threshold: 100, Minutes: 5, Active: false},
		{Metric: MetricSecUpdatesAge, Threshold: 7, Minutes: 1, Active: true},
		{Metric: MetricRebootRequired, Threshold: 3, Minutes: 1, Active: false},
		{Metric: MetricAuthFailed, Threshold: 200, Minutes: 60, Active: false},
		{Metric: MetricAVSigAge, Threshold: 3, Minutes: 1, Active: true},
		{Metric: MetricAVOff, Minutes: 1, Active: true},
		{Metric: MetricFirewallOff, Minutes: 1, Active: false},
		{Metric: MetricWUFailed, Minutes: 1, Active: true},
	}
}

// point bir dakikalık örneğin uyarı değerleri.
type point struct {
	t                          int64
	cpu, mem, swap, disk, load float64
	net                        float64 // gelen+giden Mbit/s
	temp                       float64
	hasTemp                    bool
	disks                      map[string]float64 // bölüm → doluluk %
	fullest                    string             // en dolu bölüm
	inode                      float64            // en yüksek inode doluluğu %
	hasInode                   bool               // en az bir bölümde inode bilgisi var
	fullestInode               string             // inode'u en dolu bölüm
	zombies                    float64
	hasZombies                 bool // ajan zombi sayısını gönderiyor
	iowait, steal              float64
	hasCPUSplit                bool // ajan iowait/steal gönderiyor
	conntrack, retrans         float64
	hasConntrack, hasRetrans   bool // ajan conntrack / TCP yeniden iletim gönderiyor
	psiMem, psiIO              float64
	hasPSIMem, hasPSIIO        bool // ajan PSI bellek / G/Ç gönderiyor
	fd, swapIO                 float64
	hasFD, hasSwapIO           bool // ajan file-nr / vmstat swap gönderiyor
	tcpEstab, tcpTW            float64
	hasTCPEstab, hasTCPTW      bool // ajan TCP durum sayılarını gönderiyor
	diskBusy, diskAwait        float64
	hasDiskBusy                bool // ajan diskstats meşguliyetini gönderiyor
	netErr, netDrop            float64
	hasNetErr                  bool // ajan arayüz hata/düşürme hızını gönderiyor
	clockMs                    float64
	hasClock                   bool     // ajan saat eşitleme durumunu gönderiyor
	failed                     []string // başarısız systemd birimleri
	hasFailed                  bool     // ajan birim listesini gönderiyor
	raid                       []metrics.RaidArray
	hasRaid                    bool // ajan RAID/ZFS durumunu gönderiyor
	smart                      []metrics.SmartDisk
	hasSmart                   bool // ajan SMART durumunu gönderiyor
	ups                        []metrics.UPS
	hasUPS                     bool // ajan UPS durumunu gönderiyor
	lvm                        []metrics.LVMThin
	hasLVM                     bool // ajan thin pool doluluğunu gönderiyor
	ipmi                       []metrics.IPMISensor
	hasIPMI                    bool // ajan BMC sensörlerini gönderiyor
	wg                         []metrics.WGPeer
	hasWG                      bool // ajan WireGuard eşlerini gönderiyor
	ceph                       metrics.Ceph
	hasCeph                    bool // ajan Ceph küme sağlığını gönderiyor
	swarm                      []metrics.SwarmService
	hasSwarm                   bool // ajan Swarm servislerini gönderiyor (yönetici)
	links                      []metrics.NetLink
	hasLinks                   bool // ajan arayüz bağlantı durumunu gönderiyor
	roMounts                   []string
	hasRO                      bool // ajan salt okunur bölümleri gönderiyor (ÜRÜN-134)
	// containers ad → durum ("running", "exited", "restarting"…; eski ajan: running).
	// docker: ajan Docker'a erişiyor (false ise konteyner kuralı değerlendirilmez).
	containers map[string]string
	docker     bool
	// ÜRÜN-126: çalışan konteynerlerin bellek % ve CPU % değeri (ad → değer).
	cmem, ccpu map[string]float64
	// ÜRÜN-129: healthcheck durumu "unhealthy" olan çalışan konteynerler.
	unhealthy []string
}

func pointOf(t int64, st *metrics.Stats, host *metrics.Host) point {
	p := point{t: t, cpu: st.CPU, mem: st.MemPct(), swap: st.SwapPct(), disk: st.DiskPct(), load: st.Load1}
	if host != nil && host.Threads > 0 {
		p.load = st.Load1 / float64(host.Threads)
	}
	if host != nil {
		p.docker = host.Docker
	}
	p.net = (st.NetRxBps + st.NetTxBps) * 8 / 1e6 // bayt/sn → Mbit/s
	p.temp, p.hasTemp = st.TempMax()
	if len(st.Disks) > 0 {
		p.disks = make(map[string]float64, len(st.Disks))
		best := -1.0
		for _, d := range st.Disks {
			v := 0.0
			if d.Total > 0 {
				v = 100 * float64(d.Used) / float64(d.Total)
			}
			p.disks[d.Mount] = v
			if v > best {
				best, p.fullest = v, d.Mount
			}
			if iv, ok := d.InodePct(); ok && (!p.hasInode || iv > p.inode) {
				p.inode, p.hasInode, p.fullestInode = iv, true, d.Mount
			}
		}
	}
	if st.IOWait != nil && st.Steal != nil {
		p.iowait, p.steal, p.hasCPUSplit = *st.IOWait, *st.Steal, true
	}
	if st.ConntrackPct != nil {
		p.conntrack, p.hasConntrack = *st.ConntrackPct, true
	}
	if st.FDPct != nil {
		p.fd, p.hasFD = *st.FDPct, true
	}
	if st.DiskBusyPct != nil && st.DiskAwaitMs != nil {
		p.diskBusy, p.diskAwait, p.hasDiskBusy = *st.DiskBusyPct, *st.DiskAwaitMs, true
	}
	if st.SwapInPS != nil && st.SwapOutPS != nil {
		p.swapIO, p.hasSwapIO = *st.SwapInPS+*st.SwapOutPS, true
	}
	if st.PSIMem != nil {
		p.psiMem, p.hasPSIMem = *st.PSIMem, true
	}
	if st.PSIIO != nil {
		p.psiIO, p.hasPSIIO = *st.PSIIO, true
	}
	if st.TCPRetrans != nil {
		p.retrans, p.hasRetrans = *st.TCPRetrans, true
	}
	if st.NetErrPS != nil && st.NetDropPS != nil {
		p.netErr, p.netDrop, p.hasNetErr = *st.NetErrPS, *st.NetDropPS, true
	}
	if st.ClockUnsync != nil && st.ClockErrMs != nil {
		p.clockMs, p.hasClock = *st.ClockErrMs, true
		if *st.ClockUnsync {
			p.clockMs = max(p.clockMs, clockUnsyncMs)
		}
	}
	if st.TCPEstab != nil {
		p.tcpEstab, p.hasTCPEstab = float64(*st.TCPEstab), true
	}
	if st.TCPTimeWait != nil {
		p.tcpTW, p.hasTCPTW = float64(*st.TCPTimeWait), true
	}
	if st.Zombies != nil {
		p.zombies, p.hasZombies = float64(*st.Zombies), true
	}
	if st.FailedUnits != nil {
		p.failed, p.hasFailed = *st.FailedUnits, true
	}
	if st.Raid != nil {
		p.raid, p.hasRaid = *st.Raid, true
	}
	if st.Smart != nil {
		p.smart, p.hasSmart = *st.Smart, true
	}
	if st.UPS != nil {
		p.ups, p.hasUPS = *st.UPS, true
	}
	if st.LVMThin != nil {
		p.lvm, p.hasLVM = *st.LVMThin, true
	}
	if st.IPMI != nil {
		p.ipmi, p.hasIPMI = *st.IPMI, true
	}
	if st.WireGuard != nil {
		p.wg, p.hasWG = *st.WireGuard, true
	}
	if st.Ceph != nil {
		p.ceph, p.hasCeph = *st.Ceph, true
	}
	if st.Swarm != nil {
		p.swarm, p.hasSwarm = *st.Swarm, true
	}
	if st.NetLinks != nil {
		p.links, p.hasLinks = *st.NetLinks, true
	}
	if st.RoMounts != nil {
		p.roMounts, p.hasRO = *st.RoMounts, true
	}
	if len(st.Containers) > 0 {
		p.containers = make(map[string]string, len(st.Containers))
		for _, c := range st.Containers {
			state := c.State
			if state == "" {
				state = "running"
			}
			p.containers[c.Name] = state
			if !c.Running() {
				continue
			}
			if p.cmem == nil {
				p.cmem = make(map[string]float64, len(st.Containers))
				p.ccpu = make(map[string]float64, len(st.Containers))
			}
			limit := c.MemLimit
			if limit == 0 {
				limit = st.MemTotal
			}
			p.cmem[c.Name] = containerPct(c.Mem, limit)
			p.ccpu[c.Name] = c.CPU
			if c.Health == "unhealthy" {
				p.unhealthy = append(p.unhealthy, c.Name)
			}
		}
	}
	return p
}

// containerRule konteyner adı taşıyan eşikli konteyner kuralları.
func containerRule(m string) bool { return m == MetricContainerMem || m == MetricContainerCPU }

// containerValue konteyner kuralının değeri: adlı kuralda o konteyner, adsızda
// en yüksek değerli konteyner (ad da döner). Konteyner yoksa ok=false.
func containerValue(vals map[string]float64, name string) (string, float64, bool) {
	if name != "" {
		v, ok := vals[name]
		return name, v, ok
	}
	best, bv, found := "", 0.0, false
	for n, v := range vals {
		if !found || v > bv || (v == bv && n < best) {
			best, bv, found = n, v, true
		}
	}
	return best, bv, found
}

// unhealthyOf süzgece uyan sağlıksız konteyner adları (süzgeç boşsa hepsi).
func unhealthyOf(names []string, filter string) []string {
	if filter == "" {
		return names
	}
	for _, n := range names {
		if n == filter {
			return []string{n}
		}
	}
	return nil
}

func containerPct(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return min(100, 100*float64(used)/float64(total))
}

// value kuralın bu örnekteki değeri. Disk kuralı bir bölüme bağlıysa o
// bölümün doluluğu (bölüm bu örnekte yoksa değer yok), değilse en dolu bölüm.
func (p point) value(metric, mount string) (float64, bool) {
	if metric == MetricDisk && mount != "" {
		v, ok := p.disks[mount]
		return v, ok
	}
	switch metric {
	case MetricCPU:
		return p.cpu, true
	case MetricMem:
		return p.mem, true
	case MetricSwap:
		return p.swap, true
	case MetricDisk:
		return p.disk, true
	case MetricLoad:
		return p.load, true
	case MetricNet:
		return p.net, true
	case MetricTemp:
		return p.temp, p.hasTemp
	case MetricInode:
		return p.inode, p.hasInode
	case MetricZombies:
		return p.zombies, p.hasZombies
	case MetricIOWait:
		return p.iowait, p.hasCPUSplit
	case MetricSteal:
		return p.steal, p.hasCPUSplit
	case MetricClock:
		return p.clockMs, p.hasClock
	case MetricConntrack:
		return p.conntrack, p.hasConntrack
	case MetricTCPRetrans:
		return p.retrans, p.hasRetrans
	case MetricFD:
		return p.fd, p.hasFD
	case MetricSwapIO:
		return p.swapIO, p.hasSwapIO
	case MetricTCPEstab:
		return p.tcpEstab, p.hasTCPEstab
	case MetricTCPTimeWait:
		return p.tcpTW, p.hasTCPTW
	case MetricDiskBusy:
		return p.diskBusy, p.hasDiskBusy
	case MetricDiskAwait:
		return p.diskAwait, p.hasDiskBusy
	case MetricPSIMem:
		return p.psiMem, p.hasPSIMem
	case MetricPSIIO:
		return p.psiIO, p.hasPSIIO
	case MetricNetErr:
		return p.netErr, p.hasNetErr
	case MetricNetDrop:
		return p.netDrop, p.hasNetErr
	case MetricContainerMem:
		_, v, ok := containerValue(p.cmem, mount)
		return v, ok
	case MetricContainerCPU:
		_, v, ok := containerValue(p.ccpu, mount)
		return v, ok
	case MetricFailedUnits:
		return float64(len(matchUnits(p.failed, mount))), p.hasFailed
	case MetricRaid:
		return float64(len(badRaid(p.raid, mount))), p.hasRaid
	case MetricSmart:
		return float64(len(badSmart(p.smart, mount))), p.hasSmart
	case MetricUPS:
		return float64(len(badUPS(p.ups, mount))), p.hasUPS
	case MetricIPMI:
		return float64(len(badIPMI(p.ipmi, mount))), p.hasIPMI
	case MetricWGPeer:
		_, v, _ := stalestWG(p.wg, mount)
		return v, p.hasWG
	case MetricCeph:
		return cephValue(p.ceph, mount), p.hasCeph
	case MetricSwarm:
		_, v, ok := worstSwarm(p.swarm, mount)
		return v, p.hasSwarm && ok
	case MetricLVMThin:
		_, v, _ := worstThin(p.lvm, mount)
		return v, p.hasLVM
	case MetricNetLink:
		return float64(len(downLinks(p.links, mount))), p.hasLinks
	case MetricRoFS:
		return float64(len(roOf(p.roMounts, mount))), p.hasRO
	case MetricContainerHealth:
		return float64(len(unhealthyOf(p.unhealthy, mount))), p.docker
	}
	return 0, false
}

// minCoverage pencerede bulunması gereken en az örnek sayısı: dakikaların
// %80'i (en az 1). Açılıştan hemen sonra veya ajan kesik kesik gönderirken
// birkaç örnekle yanlış uyarı başlamasın/bitmesin; eksikse değerlendirme atlanır.
func minCoverage(minutes int) int { return max(1, minutes*8/10) }

// windowAvg son `minutes` dakikalık penceredeki (now dahil) örneklerin
// ortalaması. Yeterli örnek yoksa ok=false.
func windowAvg(h []point, metric, mount string, minutes int, now int64) (float64, bool) {
	from := now - int64(minutes)*60
	sum, n := 0.0, 0
	for _, p := range h {
		if p.t <= from || p.t > now {
			continue
		}
		if v, ok := p.value(metric, mount); ok {
			sum += v
			n++
		}
	}
	if n == 0 || n < minCoverage(minutes) {
		return 0, false
	}
	return sum / float64(n), true
}

// resolveBelow tetiklenmiş kuralın bitmesi için ortalamanın inmesi gereken
// sınır: eşik eksi histerezis payı. Pay eşiğin %5'idir, en az: yüzde
// metriklerinde 2 puan, yükte 0,05, sıcaklıkta 2 °C (ağda yalnızca %5). Pay
// eşiğin yarısını geçmez (çok küçük eşikte kural hiç bitmez olmasın).
// Böylece eşiğin hemen çevresinde gidip gelen değer uyarıyı her dakika
// başlatıp bitirmez.
func resolveBelow(metric string, threshold float64) float64 {
	margin := threshold * 0.05
	switch metric {
	case MetricLoad:
		margin = max(margin, 0.05)
	case MetricTemp:
		margin = max(margin, 2)
	case MetricNet: // yalnızca eşiğin %5'i
	default: // cpu, mem, swap, disk (%)
		margin = max(margin, 2)
	}
	return threshold - min(margin, threshold/2)
}

// absentAfter tetiklenmiş kuralın değeri (bölüm veya sıcaklık sensörü artık
// raporlanmıyor) bu kadar dakika hiç gelmezse kural kapatılır: kuralın
// penceresi, en az 10 dk (bellekteki geçmişle sınırlı).
func absentAfter(minutes int) int { return min(max(minutes, 10), historyKeep) }

// valueGone ajan örnek göndermeyi sürdürürken (pencerenin en az %80'i) kuralın
// değeri son absentAfter dakikada hiç gelmediyse true: ör. bölüm ayrıldı veya
// sensör kayboldu. Aksi halde kural sonsuza dek tetiklenmiş kalırdı.
func valueGone(h []point, metric, mount string, minutes int, now int64) bool {
	n := absentAfter(minutes)
	from := now - int64(n)*60
	samples := 0
	for _, p := range h {
		if p.t <= from || p.t > now {
			continue
		}
		if _, ok := p.value(metric, mount); ok {
			return false
		}
		samples++
	}
	return samples >= minCoverage(n)
}

// lastValue geçmişte kuralın görülen son değeri (hiç yoksa 0).
func lastValue(h []point, metric, mount string) float64 {
	for i := len(h) - 1; i >= 0; i-- {
		if v, ok := h[i].value(metric, mount); ok {
			return v
		}
	}
	return 0
}

// levelOf ortalamaya göre kuralın seviyesi: kritik eşik (Threshold) aşıldıysa
// critical, uyarı eşiği (WarnThreshold > 0) aşıldıysa warning, yoksa "".
// cur tetiklenmiş kuralın mevcut seviyesidir: histerezis seviye değişiminde
// uygulanır (eşiğin hemen altına inince seviye düşmez).
func levelOf(a *store.ServerAlert, v float64, cur string) string {
	critDown := resolveBelow(a.Metric, a.Threshold)
	warnDown := 0.0
	if a.WarnThreshold > 0 {
		warnDown = resolveBelow(a.Metric, a.WarnThreshold)
	}
	switch {
	case v >= a.Threshold || (cur == store.LevelCritical && v >= critDown):
		return store.LevelCritical
	case a.WarnThreshold > 0 && (v >= a.WarnThreshold || (cur == store.LevelWarning && v >= warnDown)):
		return store.LevelWarning
	}
	return ""
}

// containerDown kuralın konteyneri son `minutes` dakikadır çalışmıyor mu:
// her örnekte (yeterli kapsama ile) ya listede değil ya da durumu running
// değil. Döndürülen değer son durum kodu (store.ContainerState*). Konteyner
// hiç görülmediyse (adı yanlış ya da ajan eski) uyarı verilmez: bilinen bir
// konteyner yalnızca son 60 dk içinde en az bir kez running görülmüş ya da
// listede çalışmıyor halde yer alan konteynerdir.
func containerDown(h []point, name string, minutes int, now int64) (float64, bool) {
	from := now - int64(minutes)*60
	seenEver, samples, downAll := false, 0, true
	lastState := ""
	for _, p := range h {
		if p.containers == nil || !p.docker {
			continue
		}
		st, listed := p.containers[name]
		if listed {
			seenEver = true
		}
		if p.t <= from || p.t > now {
			continue
		}
		samples++
		if listed && st == "running" {
			downAll = false
		}
		lastState = st
	}
	if !seenEver || samples == 0 || samples < minCoverage(minutes) || !downAll {
		return 0, false
	}
	return store.ContainerStateCode(lastState), true
}

// knownContainers son geçmişte en az bir kez görülen konteyner adları.
func knownContainers(h []point) []string {
	seen := map[string]bool{}
	var out []string
	for _, p := range h {
		for name := range p.containers {
			if !seen[name] {
				seen[name] = true
				out = append(out, name)
			}
		}
	}
	return out
}

// evaluate yeni örnekten sonra ajanın kurallarını değerlendirir ve güncel
// kuralları döner. Pencere ortalaması eşiğe ulaşınca (>=) bir kez "başladı",
// eşiğin histerezis payı kadar altına inince (resolveBelow) bir kez "bitti"
// bildirimi gider. Uyarı eşiği tanımlıysa seviye uyarı ↔ kritik arasında
// değişebilir (seviye değişimi bildirilir). Tetiklenme durumu
// veritabanındadır; yeniden başlatma aynı uyarıyı tekrar bildirmez.
// Bakım penceresindeki sunucuda yeni uyarı açılmaz ve bildirim gitmez.
func (s *Service) evaluate(ctx context.Context, p store.Probe, host *metrics.Host, st *metrics.Stats, t int64, now time.Time) ([]store.ServerAlert, error) {
	forecasts := s.updateForecasts(ctx, p.ID, st, now)
	rules, err := s.store.ServerAlerts(ctx, p.ID)
	if err != nil {
		return nil, err
	}
	s.mu.RLock()
	h := s.history[p.ID]
	s.mu.RUnlock()
	for i := range rules {
		a := &rules[i]
		a.ProbeID = p.ID
		switch a.Metric {
		case MetricOffline:
			// Veri geldi: çevrimdışı uyarısı bitti.
			if a.Firing {
				s.resolve(ctx, p, host, a, 0, now, nil)
			}
			continue
		case MetricReboot:
			continue // yeniden başlatma Ingest'te açılış zamanından tespit edilir
		case MetricCheck:
			continue // denetim sonucuyla (checks.go evalCheck); metrik örneğinde değeri yok
		}
		if SecurityMetric(a.Metric) {
			continue // güvenlik raporu ve saatlik denetimle (security.go)
		}
		if !a.Active {
			continue
		}
		if a.Metric == MetricContainer {
			s.evaluateContainer(ctx, p, host, a, h, t, now)
			continue
		}
		if a.Metric == MetricKernelErr {
			s.evaluateKernelErr(ctx, p, host, a, now)
			continue
		}
		if a.Metric == MetricContainerRestart {
			s.evaluateContainerRestart(ctx, p, host, a, now)
			continue
		}
		if a.Metric == MetricOOM {
			s.evaluateOOM(ctx, p, host, a, now)
			continue
		}
		if a.Metric == MetricPortListen {
			s.evaluatePortListen(ctx, p, host, a, now)
			continue
		}
		if a.Metric == MetricDiskForecast || a.Metric == MetricDiskFast {
			s.evaluateDiskTrend(ctx, p, host, a, h, forecasts, t, now)
			continue
		}
		v, ok := windowAvg(h, a.Metric, a.Mount, a.Minutes, t)
		switch {
		case !ok:
			if a.Firing && valueGone(h, a.Metric, a.Mount, a.Minutes, t) {
				gone := func(ev *notify.Event) { ev.GoneMinutes = absentAfter(a.Minutes) }
				s.resolve(ctx, p, host, a, lastValue(h, a.Metric, a.Mount), now, gone)
			}
		case !a.Firing:
			if lvl := levelOf(a, v, ""); lvl != "" {
				a.Level = lvl
				s.fire(ctx, p, host, a, v, now, nil, alertMount(h, a))
			}
		default:
			lvl := levelOf(a, v, a.Level)
			switch {
			case lvl == "":
				s.resolve(ctx, p, host, a, v, now, nil)
			case lvl != a.Level:
				s.changeLevel(ctx, p, host, a, lvl, v, now)
			default:
				// Uyarı sürüyor: olayın son ve en yüksek değeri güncellenir.
				if err := s.store.UpdateServerIncidentValue(ctx, a.ID, v); err != nil {
					s.log.Error("sunucu olayının değeri yazılamadı", "sunucu", p.Name, "hata", err)
				}
			}
		}
	}
	return rules, nil
}

// evaluateContainer "konteyner çalışmıyor" kuralı. Adlı kural o konteyneri,
// adsız kural bilinen (son bir saatte görülen) tüm konteynerleri izler;
// ilk çalışmayan konteyner olayın adı olur, hepsi çalışınca biter.
func (s *Service) evaluateContainer(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, h []point, t int64, now time.Time) {
	if len(h) == 0 || !h[len(h)-1].docker {
		return // ajan Docker'a erişemiyor: ne açılır ne kapanır
	}
	names := []string{a.Mount}
	if a.Mount == "" {
		names = knownContainers(h)
	}
	var downName string
	var code float64
	for _, name := range names {
		if v, down := containerDown(h, name, a.Minutes, t); down {
			downName, code = name, v
			break
		}
	}
	switch {
	case downName != "" && !a.Firing:
		a.Level = store.LevelCritical
		s.fire(ctx, p, host, a, code, now, func(ev *notify.Event) {
			ev.Message = containerStateText(code)
		}, downName)
	case downName == "" && a.Firing:
		mount := a.Mount
		if mount == "" {
			mount, _ = s.store.OpenServerAlertMount(ctx, a.ID)
		}
		s.resolve(ctx, p, host, a, 0, now, func(ev *notify.Event) { ev.Mount = mount })
	}
}

// containerStateText durum kodunun bildirimdeki metni.
func containerStateText(code float64) string {
	switch int(code) {
	case store.ContainerStateExited:
		return "exited"
	case store.ContainerStateRestarting:
		return "restarting"
	case store.ContainerStateOther:
		return "stopped"
	}
	return "Konteyner listede yok"
}

// CheckOffline örnek göndermeyi bırakan ajanlar için çevrimdışı uyarısını
// başlatır (Start 30 sn'de bir çağırır; testlerden de çağrılır). Durumu
// değişen ajanın görünümü canlı akışa yayınlanır. Devre dışı bırakılan ajanın
// veya metriği kapatılanın açık uyarıları bildirimsiz kapatılır. Bakımdaki
// sunucuda çevrimdışı uyarısı açılmaz.
func (s *Service) CheckOffline(ctx context.Context) {
	// Kilit okumadan önce alınır: tam bu arada gelen bir örnek eski
	// metrics_at ile yanlış çevrimdışı uyarısı başlatmasın.
	s.evalMu.Lock()
	defer s.evalMu.Unlock()
	probes, err := s.store.ListProbesOfKind(ctx, store.ProbeKindServer)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("ajanlar okunamadı", "hata", err)
		}
		return
	}
	all, err := s.store.AllServerAlerts(ctx)
	if err != nil {
		if ctx.Err() == nil {
			s.log.Error("sunucu uyarı kuralları okunamadı", "hata", err)
		}
		return
	}
	now := s.now()
	for _, p := range probes {
		rules := all[p.ID]
		changed := false
		if !p.Active || !p.Metrics {
			for i := range rules {
				if !rules[i].Firing {
					continue
				}
				if ok, err := s.store.ResolveServerAlertNote(ctx, rules[i].ID, now.Unix(), store.ServerIncidentResolveDisabled); err != nil {
					s.log.Error("sunucu uyarısı kapatılamadı", "hata", err)
				} else if ok {
					rules[i].Firing, rules[i].FiredAt, changed = false, 0, true
				}
			}
		} else if p.MetricsAt > 0 && !s.InMaintenance(p.ID, now) {
			// Süre son örnekten, ana sunucunun açılışından veya ajanın yeniden
			// açılmasından (hangisi yeniyse) sayılır.
			since := time.Unix(p.MetricsAt, 0)
			if s.startedAt.After(since) {
				since = s.startedAt
			}
			if t := s.armed[p.ID]; t.After(since) {
				since = t
			}
			stale := now.Sub(since)
			for i := range rules {
				a := &rules[i]
				if a.Metric != MetricOffline || !a.Active || a.Firing {
					continue
				}
				limit := max(time.Duration(a.Minutes)*time.Minute, OfflineAfter)
				if _, gone := s.goneAt(p.ID); gone {
					// Bağlantı koptuğu biliniyor: kuraldaki süre yeter.
					limit = time.Duration(a.Minutes) * time.Minute
				}
				if stale > limit {
					a.ProbeID = p.ID
					last := time.Unix(p.MetricsAt, 0)
					s.fire(ctx, p, hostOf(p), a, float64(int(stale/time.Minute)), now, func(ev *notify.Event) { ev.LastSeen = last }, "")
					changed = true
				}
			}
		}
		state := s.StateOf(p, now)
		if old, ok := s.states[p.ID]; changed || (ok && old != state) {
			s.publish(ctx, p, rules)
		}
		s.states[p.ID] = state
	}
}

// alertMount disk uyarısının ilgili olduğu bölüm: kuraldaki bölüm, yoksa son
// örnekteki en dolu bölüm.
func alertMount(h []point, a *store.ServerAlert) string {
	if a.Metric == MetricInode && len(h) > 0 {
		return h[len(h)-1].fullestInode
	}
	if a.Metric == MetricFailedUnits {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(matchUnits(h[len(h)-1].failed, ""))
	}
	if a.Metric == MetricSmart {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(badSmart(h[len(h)-1].smart, ""))
	}
	if a.Metric == MetricCeph {
		if len(h) > 0 && h[len(h)-1].hasCeph {
			return cephSubject(h[len(h)-1].ceph, a.Mount)
		}
		return a.Mount
	}
	if a.Metric == MetricSwarm {
		if len(h) > 0 {
			if n, _, ok := worstSwarm(h[len(h)-1].swarm, a.Mount); ok {
				return n
			}
		}
		return a.Mount
	}
	if a.Metric == MetricWGPeer {
		if len(h) == 0 {
			return a.Mount
		}
		if n, _, ok := stalestWG(h[len(h)-1].wg, a.Mount); ok {
			return n
		}
		return a.Mount
	}
	if a.Metric == MetricIPMI {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(badIPMI(h[len(h)-1].ipmi, a.Mount))
	}
	if a.Metric == MetricLVMThin {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		n, _, _ := worstThin(h[len(h)-1].lvm, "")
		return n
	}
	if a.Metric == MetricUPS {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(badUPS(h[len(h)-1].ups, ""))
	}
	if a.Metric == MetricRaid {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(badRaid(h[len(h)-1].raid, ""))
	}
	if a.Metric == MetricRoFS {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(roOf(h[len(h)-1].roMounts, ""))
	}
	if a.Metric == MetricNetLink {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(downLinks(h[len(h)-1].links, ""))
	}
	if a.Metric == MetricContainerHealth {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		return unitList(h[len(h)-1].unhealthy)
	}
	if containerRule(a.Metric) {
		if a.Mount != "" || len(h) == 0 {
			return a.Mount
		}
		vals := h[len(h)-1].cmem
		if a.Metric == MetricContainerCPU {
			vals = h[len(h)-1].ccpu
		}
		name, _, _ := containerValue(vals, "")
		return name
	}
	if a.Metric != MetricDisk {
		return ""
	}
	if a.Mount != "" || len(h) == 0 {
		return a.Mount
	}
	return h[len(h)-1].fullest
}

func (s *Service) event(kind string, p store.Probe, host *metrics.Host, a *store.ServerAlert, v float64, now time.Time, mount string) notify.Event {
	ev := notify.Event{
		Kind: kind, ProbeID: p.ID, MonitorName: p.Name, MonitorType: "server",
		Metric: a.Metric, Mount: mount, Value: v, Threshold: a.Threshold, Minutes: a.Minutes,
		Time: now, URL: s.URL(p.ID), Level: a.Level,
	}
	if a.Level == store.LevelWarning {
		ev.Threshold = a.WarnThreshold
	}
	if host != nil {
		ev.Target = host.Hostname
	}
	return ev
}

// fire kuralı tetikler; kural zaten tetiklenmişse (başka yoldan) bildirim gitmez.
// detail verilirse olaya ayrıntı alanlarını (LastSeen, GoneMinutes) yazar;
// metin bildirim dilinde notify tarafında üretilir. Bakım penceresindeki
// sunucuda kural tetiklenmez (olay da açılmaz).
func (s *Service) fire(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, v float64, now time.Time, detail func(*notify.Event), mount string) {
	if s.InMaintenance(p.ID, now) {
		s.log.Debug("sunucu bakımda; uyarı tetiklenmedi", "sunucu", p.Name, "metrik", a.Metric)
		return
	}
	var lastSeen int64
	if a.Metric == MetricOffline {
		lastSeen = p.MetricsAt
	}
	ok, err := s.store.FireServerAlertAt(ctx, *a, v, mount, now.Unix(), lastSeen)
	if err != nil {
		s.log.Error("sunucu uyarısı yazılamadı", "sunucu", p.Name, "metrik", a.Metric, "hata", err)
		return
	}
	a.Firing, a.FiredAt = true, now.Unix()
	if a.Level == "" {
		a.Level = store.LevelCritical
	}
	if !ok {
		return
	}
	s.log.Warn("sunucu uyarısı", "sunucu", p.Name, "metrik", a.Metric, "deger", fmt.Sprintf("%.1f", v), "esik", a.Threshold, "seviye", a.Level)
	s.timeline(ctx, timelineEvent(p.ID, now.Unix(), EventAlert, alertSubject(a.Metric, mount), alertLevel(a.Level), alertData(a, v, mount)))
	if s.notifier != nil {
		ev := s.event(notify.KindServerAlert, p, host, a, v, now, mount)
		// Gönderim sonucu (veya "bağlı kanal yok") olayın işlem geçmişine yazılsın.
		ev.IncidentID, _ = s.store.OpenServerIncidentID(ctx, a.ID)
		if detail != nil {
			detail(&ev)
		}
		s.notifier.Notify(ev)
	}
}

// changeLevel tetiklenmiş kuralın seviyesi değişti (uyarı ↔ kritik): olay
// güncellenir, işlem geçmişine yazılır ve bildirim gider (kritiğe çıkışta kritik bildirim,
// uyarıya inişte uyarı bildirimi "kritik seviyeden indi"). Bakımda bildirim gitmez.
func (s *Service) changeLevel(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, level string, v float64, now time.Time) {
	prev := a.Level
	if err := s.store.SetServerAlertLevel(ctx, a.ID, level); err != nil {
		s.log.Error("sunucu uyarısının seviyesi yazılamadı", "sunucu", p.Name, "hata", err)
		return
	}
	if err := s.store.SetServerIncidentLevel(ctx, a.ID, level, v, now.Unix()); err != nil {
		s.log.Error("sunucu olayının seviyesi yazılamadı", "sunucu", p.Name, "hata", err)
	}
	a.Level = level
	s.log.Warn("sunucu uyarısının seviyesi değişti", "sunucu", p.Name, "metrik", a.Metric, "onceki", prev, "yeni", level, "deger", fmt.Sprintf("%.1f", v))
	if s.notifier == nil || s.InMaintenance(p.ID, now) {
		return
	}
	ev := s.event(notify.KindServerAlert, p, host, a, v, now, alertMountFiring(ctx, s, a))
	ev.IncidentID, _ = s.store.OpenServerIncidentID(ctx, a.ID)
	if level == store.LevelWarning {
		ev.Downgraded = true
		ev.Threshold = a.Threshold // kritik eşikten indi
		ev.PeakLevel = store.LevelCritical
	}
	s.notifier.Notify(ev)
}

// diskRule olayda bölüm taşıyan disk kuralları.
func diskRule(m string) bool {
	return m == MetricDisk || m == MetricDiskForecast || m == MetricDiskFast || m == MetricInode
}

// alertMountFiring tetiklenmiş kuralın olaydaki bölümü (disk) ya da kuralın bölümü.
func alertMountFiring(ctx context.Context, s *Service, a *store.ServerAlert) string {
	if (diskRule(a.Metric) || containerRule(a.Metric) || a.Metric == MetricFailedUnits || a.Metric == MetricRaid || a.Metric == MetricSmart || a.Metric == MetricUPS || a.Metric == MetricLVMThin || a.Metric == MetricIPMI || a.Metric == MetricWGPeer || a.Metric == MetricSwarm || a.Metric == MetricCeph || a.Metric == MetricContainerHealth || a.Metric == MetricContainerRestart || a.Metric == MetricOOM || a.Metric == MetricNetLink || a.Metric == MetricRoFS || SecurityMetric(a.Metric)) && a.Mount == "" {
		if m, err := s.store.OpenServerAlertMount(ctx, a.ID); err == nil {
			return m
		}
	}
	return a.Mount
}

// resolve tetiklenmiş kuralı bitirir ve "düzeldi" bildirimi gönderir. Bölümsüz
// disk kuralında bildirimdeki bölüm, uyarı başladığında dolan bölümdür
// (geçmiş kaydından okunur; o an en dolu bölüm başka olabilir). Bakımdaki
// sunucuda olay kapanır ama bildirim gitmez.
func (s *Service) resolve(ctx context.Context, p store.Probe, host *metrics.Host, a *store.ServerAlert, v float64, now time.Time, detail func(*notify.Event)) {
	mount := a.Mount
	if (diskRule(a.Metric) || containerRule(a.Metric) || a.Metric == MetricContainer || a.Metric == MetricFailedUnits || a.Metric == MetricRaid || a.Metric == MetricSmart || a.Metric == MetricUPS || a.Metric == MetricLVMThin || a.Metric == MetricIPMI || a.Metric == MetricWGPeer || a.Metric == MetricSwarm || a.Metric == MetricCeph || a.Metric == MetricContainerHealth || a.Metric == MetricContainerRestart || a.Metric == MetricOOM || a.Metric == MetricNetLink || a.Metric == MetricRoFS || SecurityMetric(a.Metric)) && mount == "" {
		var err error
		if mount, err = s.store.OpenServerAlertMount(ctx, a.ID); err != nil {
			s.log.Error("sunucu uyarısının bölümü okunamadı", "sunucu", p.Name, "hata", err)
		}
	}
	if a.Metric != MetricOffline && a.Metric != MetricContainer {
		// Olayın kapanış değeri (son ortalama) kapatmadan önce yazılır.
		if err := s.store.UpdateServerIncidentValue(ctx, a.ID, v); err != nil {
			s.log.Error("sunucu olayının değeri yazılamadı", "sunucu", p.Name, "hata", err)
		}
	}
	// Kapatılacak olay: "düzeldi" bildiriminin sonucu onun işlem geçmişine yazılır.
	incidentID, _ := s.store.OpenServerIncidentID(ctx, a.ID)
	var peak string
	if incidentID != 0 {
		if inc, err := s.store.GetIncident(ctx, incidentID); err == nil {
			peak = store.ParseServerIncidentData(inc.Data).PeakLevel
		}
	}
	prevLevel := a.Level
	ok, err := s.store.ResolveServerAlert(ctx, a.ID, now.Unix())
	if err != nil {
		s.log.Error("sunucu uyarısı kapatılamadı", "sunucu", p.Name, "metrik", a.Metric, "hata", err)
		return
	}
	a.Firing, a.FiredAt, a.Level = false, 0, ""
	if !ok {
		return
	}
	s.log.Info("sunucu uyarısı bitti", "sunucu", p.Name, "metrik", a.Metric, "bolum", mount)
	s.timeline(ctx, timelineEvent(p.ID, now.Unix(), EventAlertResolved, alertSubject(a.Metric, mount), store.EventInfo, alertData(a, v, mount)))
	if s.notifier != nil && !s.InMaintenance(p.ID, now) {
		a.Level = prevLevel
		ev := s.event(notify.KindServerResolved, p, host, a, v, now, mount)
		a.Level = ""
		ev.IncidentID, ev.PeakLevel = incidentID, peak
		if detail != nil {
			detail(&ev)
		}
		s.notifier.Notify(ev)
	}
}
