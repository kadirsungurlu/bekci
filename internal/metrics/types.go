// Package metrics sunucu takibinin ortak veri tipleridir: ajan ("uptime probe")
// bunları toplayıp gönderir, ana sunucu saklar ve arayüze sunar. Alan adları
// JSON sözleşmesidir (docs/PLAN.md §12); değiştirmek ajan ile sunucu arasında
// uyumsuzluk yaratır, yeni alanlar sadece eklenir.
package metrics

import (
	"math"
	"strings"
)

// Sınırlar: bozuk veya kötü niyetli bir ajanın veritabanını şişirmemesi için
// sunucu gelen örneği Sanitize ile bunlara kırpar.
const (
	MaxDisks      = 32
	MaxTemps      = 32
	MaxContainers = 200
	MaxText       = 128
	// MaxFailedUnits örnekte taşınan en çok başarısız systemd birimi.
	MaxFailedUnits = 50
	MaxBodyBytes   = 256 << 10
	MaxEvents      = 50
)

// Sample ajanın tek gönderimi. Stats ile Unavailable'dan yalnızca biri doludur.
type Sample struct {
	Time        int64  `json:"time"`                  // unix milisaniye (ajan saati)
	Host        *Host  `json:"host,omitempty"`        // sabit bilgiler; her örnekte gönderilir
	Stats       *Stats `json:"stats,omitempty"`       // ölçümler
	Unavailable string `json:"unavailable,omitempty"` // metrik toplanamıyorsa nedeni (ör. host bağlanmamış)
	// Events son gönderimden beri görülen anlık olaylar. Eski panel alanı yok
	// sayar; eski ajan göndermez. Ajan gönderim başarılı olana dek saklar;
	// tekrar gelen olay panelde (zaman, tür, konu) ile elenir.
	Events []HostEvent `json:"events,omitempty"`
}

// HostEventOOM çekirdeğin bellek yetmeyince süreç öldürmesi.
const HostEventOOM = "oom"

// HostEvent ajanın sunucuda gördüğü anlık olay.
type HostEvent struct {
	Time    int64  `json:"time"`              // unix saniye (ajan saati)
	Kind    string `json:"kind"`              // HostEventOOM ya da KernelEventKinds
	Subject string `json:"subject,omitempty"` // süreç adı ("" : ad okunamadı, yalnız sayaç arttı)
	PID     int    `json:"pid,omitempty"`
	Count   int    `json:"count,omitempty"` // aynı turda aynı konuda kaç kez
	Text    string `json:"text,omitempty"`  // çekirdek hata satırı: ilk satırın kendisi
}

// Host sunucunun sabit (nadiren değişen) bilgileri.
type Host struct {
	Hostname string `json:"hostname"`
	OS       string `json:"os"`       // "linux"
	Platform string `json:"platform"` // "ubuntu 24.04", "almalinux 9.4"
	Kernel   string `json:"kernel"`   // "6.8.0-45-generic"
	Arch     string `json:"arch"`     // "x86_64"
	CPUModel string `json:"cpu_model"`
	Cores    int    `json:"cores"`   // fiziksel çekirdek
	Threads  int    `json:"threads"` // mantıksal çekirdek (yük/çekirdek hesabında kullanılır)
	MemTotal uint64 `json:"mem_total"`
	BootTime int64  `json:"boot_time"` // unix saniye
	Docker   bool   `json:"docker"`    // Docker API'sine erişilebiliyor mu
}

// Stats bir örnekteki ölçümler. Hızlar (Bps) iki örnek arasındaki farktan
// hesaplanır; ajan ilk örneği yalnızca sayaçları hazırlamak için alır, göndermez.
// Toplanmış (rollup) kayıtlarda değerler kova ortalamasıdır; CPUMax kovadaki
// en yüksek CPU'dur (1 dakikalık örnekte boştur).
type Stats struct {
	CPU    float64 `json:"cpu"`               // % (0-100, tüm çekirdekler)
	CPUMax float64 `json:"cpu_max,omitempty"` // yalnızca toplanmış kayıtlarda

	Load1  float64 `json:"load1"`
	Load5  float64 `json:"load5"`
	Load15 float64 `json:"load15"`

	MemTotal  uint64 `json:"mem_total"`
	MemUsed   uint64 `json:"mem_used"`  // önbellek/tampon hariç (free'deki "used")
	MemCache  uint64 `json:"mem_cache"` // önbellek + tampon
	SwapTotal uint64 `json:"swap_total"`
	SwapUsed  uint64 `json:"swap_used"`

	DiskReadBps  float64 `json:"disk_read_bps"` // bayt/sn, tüm fiziksel diskler
	DiskWriteBps float64 `json:"disk_write_bps"`
	NetRxBps     float64 `json:"net_rx_bps"` // bayt/sn, sanal olmayan arayüzlerin toplamı (lo, veth, docker*, br-* hariç)
	NetTxBps     float64 `json:"net_tx_bps"`

	Uptime int64 `json:"uptime"` // saniye

	// Zombies durumu Z olan süreç sayısı (Linux /proc). nil: bilinmiyor (eski
	// ajan, Windows); 0 geçerli değerdir.
	Zombies *int `json:"zombies,omitempty"`

	// IOWait ve Steal CPU süresinin disk G/Ç beklemesi ve sanallaştırma
	// katmanınca çalınan payı (%, tüm çekirdekler; Linux /proc/stat).
	// nil: bilinmiyor (eski ajan, Windows); panel kuralı değerlendirmez.
	IOWait *float64 `json:"iowait_pct,omitempty"`
	Steal  *float64 `json:"steal_pct,omitempty"`

	// ConntrackPct conntrack tablosunun doluluğu (%, girdi / nf_conntrack_max),
	// Conntrack girdi sayısı; TCPRetrans iki örnek arasında giden TCP
	// kesimlerinin yeniden iletilen payı (%). ÜRÜN-110, Linux. nil: bilinmiyor
	// (eski ajan, Windows, conntrack modülü yüklü değil).
	ConntrackPct *float64 `json:"conntrack_pct,omitempty"`
	Conntrack    *int64   `json:"conntrack,omitempty"`
	TCPRetrans   *float64 `json:"tcp_retrans_pct,omitempty"`
	// TCPEstab kurulu TCP bağlantısı (snmp CurrEstab: ESTABLISHED +
	// CLOSE_WAIT), TCPTimeWait TIME_WAIT bağlantı sayısı (sockstat tw).
	// ÜRÜN-131, Linux; nil: bilinmiyor.
	TCPEstab    *int64 `json:"tcp_estab,omitempty"`
	TCPTimeWait *int64 `json:"tcp_timewait,omitempty"`

	// PSICPU, PSIMem, PSIIO kaynak baskısı: son 60 sn içinde en az bir
	// görevin CPU/bellek/G/Ç beklediği sürenin payı (%, /proc/pressure/*
	// "some avg60"; ÜRÜN-117, Linux 4.20+ ve psi açık). nil: bilinmiyor.
	PSICPU *float64 `json:"psi_cpu,omitempty"`
	PSIMem *float64 `json:"psi_mem,omitempty"`
	PSIIO  *float64 `json:"psi_io,omitempty"`

	// NetErrPS ve NetDropPS iki örnek arasında arayüz başına giriş+çıkış
	// hata ve düşürülen paket hızının en kötüsü (paket/sn; ÜRÜN-115, Linux
	// /proc/net/dev ve Windows GetIfEntry2). nil: bilinmiyor (eski ajan).
	NetErrPS  *float64 `json:"net_err_ps,omitempty"`
	NetDropPS *float64 `json:"net_drop_ps,omitempty"`

	// FDPct açık dosya tanıtıcısı doluluğu (% , /proc/sys/fs/file-nr
	// kullanılan / fs.file-max; ÜRÜN-118, Linux), FDUsed kullanılan sayı.
	// SwapInPS/SwapOutPS iki örnek arasında swap'tan okunan/yazılan sayfa/sn
	// (/proc/vmstat pswpin/pswpout). nil: bilinmiyor.
	FDPct     *float64 `json:"fd_pct,omitempty"`
	FDUsed    *int64   `json:"fd_used,omitempty"`
	SwapInPS  *float64 `json:"swap_in_ps,omitempty"`
	SwapOutPS *float64 `json:"swap_out_ps,omitempty"`

	// DiskBusyPct iki örnek arasında en meşgul fiziksel diskin meşguliyeti
	// (% , /proc/diskstats io_ticks), DiskBusyDev o diskin adı; DiskAwaitMs
	// disk başına ortalama G/Ç bekleme süresinin en kötüsü (ms, okuma+yazma
	// süresi / işlem sayısı; işlem yoksa 0). ÜRÜN-124, Linux. nil: bilinmiyor.
	DiskBusyPct *float64 `json:"disk_busy_pct,omitempty"`
	DiskBusyDev string   `json:"disk_busy_dev,omitempty"`
	DiskAwaitMs *float64 `json:"disk_await_ms,omitempty"`

	// ClockUnsync çekirdek saati NTP ile eşitlenmemiş (adjtimex STA_UNSYNC
	// ya da TIME_ERROR); ClockErrMs çekirdeğin tahmini en büyük saat hatası
	// (maxerror, ms). nil: bilinmiyor (eski ajan, Windows).
	ClockUnsync *bool    `json:"clock_unsync,omitempty"`
	ClockErrMs  *float64 `json:"clock_err_ms,omitempty"`

	// FailedUnits durumu failed olan systemd birimleri (systemctl list-units
	// --state=failed). nil: bilinmiyor (eski ajan, Windows, systemd yok);
	// boş dizi: başarısız birim yok.
	FailedUnits *[]string `json:"failed_units,omitempty"`

	// Raid md dizileri ve ZFS havuzlarının sağlığı (ÜRÜN-116, Linux). nil:
	// bilinmiyor (eski ajan, Windows, mdstat ve zpool yok); boş dizi: dizi yok.
	Raid *[]RaidArray `json:"raid,omitempty"`

	// Smart disklerin SMART sağlık özeti (ÜRÜN-132, Linux, smartctl 7+).
	// nil: bilinmiyor (smartctl yok, yetki yok, ilk okuma sürüyor).
	Smart *[]SmartDisk `json:"smart,omitempty"`

	// UPS yerel NUT/apcupsd sunucularının bildirdiği UPS'ler (ÜRÜN-139).
	// nil: bilinmiyor (eski ajan, upsd/apcupsd yok); boş dizi: UPS yok.
	UPS *[]UPS `json:"ups,omitempty"`

	// LVMThin LVM thin pool doluluğu (ÜRÜN-140, Linux). nil: bilinmiyor
	// (eski ajan, Windows, lvs yok); boş dizi: thin pool yok.
	LVMThin *[]LVMThin `json:"lvm_thin,omitempty"`

	// IPMI BMC sensörleri (ÜRÜN-142, Linux). nil: bilinmiyor (eski ajan,
	// BMC aygıtı ya da ipmitool yok); boş dizi: okunan sensör yok.
	// WireGuard eşlerinin son el sıkışma tazeliği (ÜRÜN-152, Linux). nil:
	// bilinmiyor (eski ajan, Windows, wg yok ya da yetki yok); boş: eş yok.
	WireGuard *[]WGPeer `json:"wireguard,omitempty"`

	// Docker Swarm servis kopyaları (ÜRÜN-163). nil: bilinmiyor (Docker yok,
	// düğüm Swarm yöneticisi değil, eski ajan); boş: servis yok.
	Swarm *[]SwarmService `json:"swarm,omitempty"`

	// Ceph küme sağlığı (ÜRÜN-160). nil: bilinmiyor (ceph.conf yok, ceph
	// yok, monitörlere ulaşılamadı, eski ajan).
	Ceph *Ceph `json:"ceph,omitempty"`

	IPMI *[]IPMISensor `json:"ipmi,omitempty"`

	// RoMounts yazılabilir olması beklenirken salt okunura düşmüş bölümler
	// (ÜRÜN-134, Linux): bu ajan çalışırken rw görülmüş ya da fstab'da rw.
	// nil: bilinmiyor (eski ajan, Windows); boş dizi: sorun yok.
	RoMounts *[]string `json:"ro_mounts,omitempty"`

	// NetLinks fiziksel ve yönetimsel açık arayüzlerin bağlantı durumu ve
	// hızı (ÜRÜN-130, Linux sysfs). nil: bilinmiyor (eski ajan, Windows).
	NetLinks *[]NetLink `json:"net_links,omitempty"`

	// Procs en çok CPU/bellek kullanan süreçler (Linux, anlık). Panel
	// veritabanına yazmaz, yalnız son örnekte gösterir.
	Procs []Proc `json:"procs,omitempty"`

	Disks      []Disk      `json:"disks,omitempty"`
	Temps      []Temp      `json:"temps,omitempty"`
	Containers []Container `json:"containers,omitempty"`
}

// Disk bağlı bir dosya sistemi (sanal/geçici olanlar hariç: tmpfs, overlay, squashfs…).
type Disk struct {
	Mount  string `json:"mount"`  // host'taki bağlama noktası, ör. "/" veya "/data"
	Device string `json:"device"` // "/dev/sda1"
	FS     string `json:"fs"`     // "ext4"
	Total  uint64 `json:"total"`
	Used   uint64 `json:"used"`
	// Inode sayıları (Linux statfs Files/Ffree). Eski ajanda, Windows'ta ve
	// dinamik inode'lu dosya sistemlerinde boş: inode kuralı değerlendirilmez.
	Inodes     uint64 `json:"inodes,omitempty"`
	InodesUsed uint64 `json:"inodes_used,omitempty"`
	// ReadOnly bölüm salt okunur bağlı (Linux mountinfo; ÜRÜN-134).
	ReadOnly bool `json:"ro,omitempty"`
}

// InodePct bölümün inode doluluğu %; bilgi yoksa ok=false.
func (d Disk) InodePct() (float64, bool) {
	if d.Inodes == 0 {
		return 0, false
	}
	return 100 * float64(d.InodesUsed) / float64(d.Inodes), true
}

// Temp bir sıcaklık sensörü (°C).
type Temp struct {
	Name string  `json:"name"`
	C    float64 `json:"c"`
}

// Container bir Docker konteyneri. Eski ajanlar yalnızca çalışanları, State
// olmadan gönderir; yeni ajanlar durmuş/yeniden başlayan konteynerleri de
// State ile (running | restarting | exited | paused | dead | created) bildirir;
// çalışmayan konteynerde ölçüm alanları sıfırdır.
type Container struct {
	ID       string  `json:"id"`   // kısa (12 karakter)
	Name     string  `json:"name"` // baştaki "/" olmadan
	CPU      float64 `json:"cpu"`  // % (0-100, tüm host'a göre; 4 çekirdekte tek çekirdeği dolduran = 25)
	Mem      uint64  `json:"mem"`  // bayt (önbellek hariç, docker stats'taki değer)
	MemLimit uint64  `json:"mem_limit,omitempty"`
	NetRxBps float64 `json:"net_rx_bps"`
	NetTxBps float64 `json:"net_tx_bps"`
	State    string  `json:"state,omitempty"`
	// Health Docker healthcheck durumu: healthy | unhealthy | starting;
	// healthcheck tanımlı değilse boş (ÜRÜN-129).
	Health string `json:"health,omitempty"`
}

// Running konteyner çalışıyor mu (State boşsa eski ajan: listede olan çalışır).
func (c Container) Running() bool { return c.State == "" || c.State == "running" }

// MemPct RAM kullanım yüzdesi.
func (s *Stats) MemPct() float64 { return pct(s.MemUsed, s.MemTotal) }

// SwapPct swap kullanım yüzdesi (swap yoksa 0).
func (s *Stats) SwapPct() float64 { return pct(s.SwapUsed, s.SwapTotal) }

// DiskPct en dolu diskin kullanım yüzdesi.
func (s *Stats) DiskPct() float64 {
	m := 0.0
	for _, d := range s.Disks {
		m = max(m, pct(d.Used, d.Total))
	}
	return m
}

// TempMax en sıcak sensör (sensör yoksa 0, false).
func (s *Stats) TempMax() (float64, bool) {
	if len(s.Temps) == 0 {
		return 0, false
	}
	m := s.Temps[0].C
	for _, t := range s.Temps[1:] {
		m = max(m, t.C)
	}
	return m, true
}

func pct(used, total uint64) float64 {
	if total == 0 {
		return 0
	}
	return 100 * float64(used) / float64(total)
}

// Sanitize gelen örneği sınırlara kırpar ve anlamsız değerleri düzeltir
// (negatif/NaN sayılar 0, yüzdeler 0-100, metinler MaxText).
func (s *Sample) Sanitize() {
	s.Unavailable = clip(s.Unavailable)
	if len(s.Events) > MaxEvents {
		s.Events = s.Events[:MaxEvents]
	}
	for i := range s.Events {
		e := &s.Events[i]
		e.Kind, e.Subject, e.Text = clip(e.Kind), clip(e.Subject), clip(e.Text)
		e.PID, e.Count = max(e.PID, 0), max(e.Count, 1)
	}
	if h := s.Host; h != nil {
		for _, p := range []*string{&h.Hostname, &h.OS, &h.Platform, &h.Kernel, &h.Arch, &h.CPUModel} {
			*p = clip(*p)
		}
		h.Cores, h.Threads = max(h.Cores, 0), max(h.Threads, 0)
		h.BootTime = max(h.BootTime, 0)
	}
	st := s.Stats
	if st == nil {
		return
	}
	st.CPU, st.CPUMax = pctVal(st.CPU), pctVal(st.CPUMax)
	for _, p := range []*float64{&st.Load1, &st.Load5, &st.Load15, &st.DiskReadBps, &st.DiskWriteBps, &st.NetRxBps, &st.NetTxBps} {
		*p = nonNeg(*p)
	}
	st.MemUsed, st.SwapUsed = min(st.MemUsed, st.MemTotal), min(st.SwapUsed, st.SwapTotal)
	st.Uptime = max(st.Uptime, 0)
	if st.Conntrack != nil && *st.Conntrack < 0 {
		st.Conntrack = nil
	}
	if st.FDUsed != nil && *st.FDUsed < 0 {
		st.FDUsed = nil
	}
	for _, p := range []**float64{&st.IOWait, &st.Steal, &st.ConntrackPct, &st.TCPRetrans, &st.PSICPU, &st.PSIMem, &st.PSIIO, &st.FDPct, &st.DiskBusyPct} {
		if *p != nil {
			v := pctVal(**p)
			*p = &v
		}
	}
	for _, p := range []**float64{&st.NetErrPS, &st.NetDropPS, &st.SwapInPS, &st.SwapOutPS, &st.DiskAwaitMs} {
		if *p != nil {
			v := nonNeg(**p)
			*p = &v
		}
	}
	if st.ClockErrMs != nil {
		v := min(max(*st.ClockErrMs, 0), 1e6)
		st.ClockErrMs = &v
	}
	for _, p := range []**int64{&st.TCPEstab, &st.TCPTimeWait} {
		if *p != nil && **p < 0 {
			*p = nil
		}
	}
	if st.Zombies != nil && *st.Zombies < 0 {
		z := 0
		st.Zombies = &z
	}
	if st.RoMounts != nil {
		r := *st.RoMounts
		if len(r) > MaxDisks {
			r = r[:MaxDisks]
		}
		out := make([]string, 0, len(r))
		for _, m := range r {
			if m = clip(strings.TrimSpace(m)); m != "" {
				out = append(out, m)
			}
		}
		st.RoMounts = &out
	}
	if st.NetLinks != nil {
		l := *st.NetLinks
		if len(l) > MaxNetLinks {
			l = l[:MaxNetLinks]
		}
		out := make([]NetLink, 0, len(l))
		for _, n := range l {
			n.Name = clip(strings.TrimSpace(n.Name))
			n.SpeedMbps = min(max(n.SpeedMbps, 0), 1000000)
			if n.Name != "" {
				out = append(out, n)
			}
		}
		st.NetLinks = &out
	}
	if st.Raid != nil {
		r := *st.Raid
		if len(r) > MaxRaid {
			r = r[:MaxRaid]
		}
		out := make([]RaidArray, 0, len(r))
		for _, a := range r {
			a.Name, a.Kind, a.Detail = clip(strings.TrimSpace(a.Name)), clip(a.Kind), clip(a.Detail)
			switch a.State {
			case RaidOK, RaidDegraded, RaidRecovering, RaidResync, RaidFailed:
			default:
				a.State = RaidFailed
			}
			if a.Name != "" {
				out = append(out, a)
			}
		}
		st.Raid = &out
	}
	if st.Smart != nil {
		r := *st.Smart
		if len(r) > MaxSmart {
			r = r[:MaxSmart]
		}
		out := make([]SmartDisk, 0, len(r))
		for _, d := range r {
			d.Name, d.Model, d.Detail = clip(strings.TrimSpace(d.Name)), clip(d.Model), clip(d.Detail)
			switch d.State {
			case SmartOK, SmartWarning, SmartFailed:
			default:
				d.State = SmartWarning
			}
			if d.Name != "" {
				out = append(out, d)
			}
		}
		st.Smart = &out
	}
	if st.LVMThin != nil {
		r := *st.LVMThin
		if len(r) > MaxLVMThin {
			r = r[:MaxLVMThin]
		}
		out := make([]LVMThin, 0, len(r))
		for _, t := range r {
			t.Name, t.Data, t.Meta = clip(strings.TrimSpace(t.Name)), pctVal(t.Data), pctVal(t.Meta)
			if t.Name != "" {
				out = append(out, t)
			}
		}
		st.LVMThin = &out
	}
	if st.WireGuard != nil {
		r := *st.WireGuard
		if len(r) > MaxWGPeers {
			r = r[:MaxWGPeers]
		}
		out := make([]WGPeer, 0, len(r))
		for _, p := range r {
			p.Iface, p.Peer, p.Allowed = clip(strings.TrimSpace(p.Iface)), clip(strings.TrimSpace(p.Peer)), clip(strings.TrimSpace(p.Allowed))
			p.Age = max(0, p.Age)
			if p.Iface != "" && p.Peer != "" {
				out = append(out, p)
			}
		}
		st.WireGuard = &out
	}
	if st.Ceph != nil {
		v := *st.Ceph
		v.Health, v.Summary = clip(strings.TrimSpace(v.Health)), clip(strings.TrimSpace(v.Summary))
		v.OSDs, v.OSDUp, v.OSDIn = max(0, v.OSDs), max(0, v.OSDUp), max(0, v.OSDIn)
		v.OSDUp, v.OSDIn = min(v.OSDUp, v.OSDs), min(v.OSDIn, v.OSDs)
		if len(v.Checks) > MaxCephChecks {
			v.Checks = v.Checks[:MaxCephChecks]
		}
		checks := make([]string, 0, len(v.Checks))
		for _, k := range v.Checks {
			if k = clip(strings.TrimSpace(k)); k != "" {
				checks = append(checks, k)
			}
		}
		v.Checks = checks
		if v.Health == "" {
			st.Ceph = nil
		} else {
			st.Ceph = &v
		}
	}
	if st.Swarm != nil {
		r := *st.Swarm
		if len(r) > MaxSwarmServices {
			r = r[:MaxSwarmServices]
		}
		out := make([]SwarmService, 0, len(r))
		for _, v := range r {
			v.Name, v.Mode = clip(strings.TrimSpace(v.Name)), clip(strings.TrimSpace(v.Mode))
			v.Desired, v.Running = max(0, v.Desired), max(0, v.Running)
			if v.Name != "" {
				out = append(out, v)
			}
		}
		st.Swarm = &out
	}
	if st.IPMI != nil {
		r := *st.IPMI
		if len(r) > MaxIPMI {
			r = r[:MaxIPMI]
		}
		out := make([]IPMISensor, 0, len(r))
		for _, x := range r {
			x.Name, x.Unit = clip(strings.TrimSpace(x.Name)), clip(strings.TrimSpace(x.Unit))
			if x.Value != nil && (math.IsNaN(*x.Value) || math.IsInf(*x.Value, 0)) {
				x.Value = nil
			}
			switch x.Status {
			case "ok", "nc", "cr", "nr":
			default:
				continue
			}
			if x.Name != "" {
				out = append(out, x)
			}
		}
		st.IPMI = &out
	}
	if st.UPS != nil {
		r := *st.UPS
		if len(r) > MaxUPS {
			r = r[:MaxUPS]
		}
		out := make([]UPS, 0, len(r))
		for _, u := range r {
			u.Name, u.Source, u.Status, u.Model = clip(u.Name), clip(u.Source), clip(u.Status), clip(u.Model)
			if u.Charge != nil {
				v := pctVal(*u.Charge)
				u.Charge = &v
			}
			if u.Load != nil {
				v := nonNeg(*u.Load)
				u.Load = &v
			}
			if u.RuntimeMin != nil {
				v := nonNeg(*u.RuntimeMin)
				u.RuntimeMin = &v
			}
			if u.Name != "" {
				out = append(out, u)
			}
		}
		st.UPS = &out
	}
	if st.FailedUnits != nil {
		u := *st.FailedUnits
		if len(u) > MaxFailedUnits {
			u = u[:MaxFailedUnits]
		}
		out := make([]string, 0, len(u))
		for _, n := range u {
			if n = clip(strings.TrimSpace(n)); n != "" {
				out = append(out, n)
			}
		}
		st.FailedUnits = &out
	}
	if len(st.Disks) > MaxDisks {
		st.Disks = st.Disks[:MaxDisks]
	}
	for i := range st.Disks {
		d := &st.Disks[i]
		d.Mount, d.Device, d.FS = clip(d.Mount), clip(d.Device), clip(d.FS)
		d.Used = min(d.Used, d.Total)
		d.InodesUsed = min(d.InodesUsed, d.Inodes)
	}
	if len(st.Temps) > MaxTemps {
		st.Temps = st.Temps[:MaxTemps]
	}
	for i := range st.Temps {
		t := &st.Temps[i]
		t.Name = clip(t.Name)
		if t.C != t.C || t.C < -100 || t.C > 200 { // NaN veya anlamsız
			t.C = 0
		}
	}
	if len(st.Procs) > MaxProcs {
		st.Procs = st.Procs[:MaxProcs]
	}
	for i := range st.Procs {
		p := &st.Procs[i]
		p.Name, p.CPU = clip(p.Name), pctVal(p.CPU)
	}
	if len(st.Containers) > MaxContainers {
		st.Containers = st.Containers[:MaxContainers]
	}
	for i := range st.Containers {
		c := &st.Containers[i]
		c.ID, c.Name, c.State = clip(c.ID), clip(c.Name), clip(c.State)
		c.CPU = pctVal(c.CPU)
		c.NetRxBps, c.NetTxBps = nonNeg(c.NetRxBps), nonNeg(c.NetTxBps)
	}
}

func clip(s string) string {
	s = strings.ToValidUTF8(strings.TrimSpace(s), "")
	if r := []rune(s); len(r) > MaxText {
		return string(r[:MaxText])
	}
	return s
}

func nonNeg(v float64) float64 {
	if v != v || v < 0 || v > 1e15 { // NaN, negatif veya taşma
		return 0
	}
	return v
}

func pctVal(v float64) float64 { return min(nonNeg(v), 100) }
