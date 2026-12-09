import Foundation

/// Taslak (denetim-mobil/tasarim2/taslak.html) rng(): mulberry32, JS `|0` ve Math.imul taşmasıyla birebir.
struct TaslakRNG {
    private var seed: Int32
    init(_ s: Int) { seed = Int32(truncatingIfNeeded: s) }
    mutating func next() -> Double {
        seed = seed &+ Int32(0x6D2B79F5)
        let s = UInt32(bitPattern: seed)
        var t = (s ^ (s >> 15)) &* (1 | s)
        t = (t &+ ((t ^ (t >> 7)) &* (61 | t))) ^ t
        return Double(t ^ (t >> 14)) / 4294967296
    }

    /// Taslak lat(): gürültülü yanıt süresi dizisi (JS Math.round: .5 yukarı).
    static func lat(_ seed: Int, _ n: Int, _ base: Double, _ jit: Double, _ spikes: Double = 0) -> [Int] {
        var r = TaslakRNG(seed)
        var a: [Int] = []
        var v = base
        for _ in 0..<n {
            v = v * 0.7 + (base + (r.next() - 0.5) * jit) * 0.3
            var x = v
            if r.next() < spikes { x += base * (0.8 + r.next()) }
            a.append(Int((x + 0.5).rounded(.down)))
        }
        return a
    }
}

/// Örnek panel: bellekte sahte veri, ağ yok. Giriş ekranındaki "Örnek paneli dene" ve App Review için.
/// Eylemler (onay, erteleme, bakım) bellekte çalışır, böylece her akış denenebilir.
/// Veri onaylı taslakla aynıdır (13 izleyici, 6 sunucu, olaylar); "şimdi" bugün 14:35 yerel saattir.
final class DemoAPI: PanelAPI {
    enum Scenario: String { case problem, calm }

    private let scenario: Scenario
    private var incidentsStore: [Incident]
    private var serversStore: [ServerItem]
    private var maintenanceStore: [MaintenanceItem] = []
    private var nextMaintenanceId = 900
    // Elle olay (536): güncellemeler ve etkilenen izleyiciler cihazda tutulur.
    private var updatesStore: [Int: [IncidentUpdate]] = [:]
    private var affectedStore: [Int: [Int]] = [:]
    private var nextIncidentId = 700
    private var nextUpdateId = 50
    /// İzleyici formunun bellekteki kayıtları (ekle/düzenle denenebilsin).
    var formStore: [Int: MonitorEditData] = [:]
    var nextMonitorId = 100
    /// Bakım yönetimi örnek listesi (MaintenanceAPI.swift).
    var demoMaint: [Maintenance]?
    /// Sunucu yönetimi (540) bellekteki kayıtları.
    let serverManage = DemoServerManage()
    var demoNow: Int { base }
    /// Durum sayfası duyuruları örnek listesi (StatusPagesAPI.swift), sayfa kimliğine göre.
    var demoAnn: [Int: [Announcement]]?
    /// Bildirim kanallarının aç/kapat durumu (ChannelsAPI.swift), kanal kimliğine göre.
    var demoChannelActive: [Int: Bool] = [:]
    // Yönetici ekranları (542): rol değişikliği işlem kaydına düşer.
    var demoUsers: [UserRow]?
    var demoAuditRows: [AuditRow]?
    // Kontrol noktaları ve etiketler (541, ProbesTagsAPI.swift).
    var demoTagRows: [TagRow]?
    var demoProbeRequested = false
    var demoProbeUpdated = false
    var scenarioIsProblem: Bool { scenario == .problem }
    private let base: Int

    /// Taslağın sabit saati: bugün 14:35 (yerel).
    static var defaultNow: Int {
        let d = Calendar.current.date(bySettingHour: 14, minute: 35, second: 0, of: Date()) ?? Date()
        return Int(d.timeIntervalSince1970)
    }

    /// Bugünden `day` gün kaydırılmış günün hh:mm anı (yerel saat).
    static func at(_ now: Int, day: Int = 0, _ h: Int, _ m: Int) -> Int {
        let cal = Calendar.current
        let today = cal.startOfDay(for: Date(timeIntervalSince1970: TimeInterval(now)))
        let d = cal.date(byAdding: .day, value: day, to: today) ?? today
        let t = cal.date(bySettingHour: h, minute: m, second: 0, of: d) ?? d
        return Int(t.timeIntervalSince1970)
    }

    // MARK: Taslak verisi

    struct DemoMonitor {
        let id: Int
        let name: String
        let type: String
        let target: String
        let uptime: Double?
        let seed: Int
        let base: Double
        let jit: Double
        let spikes: Double
        let downHours: [Int]
        var paused = false
        var maint = false
        var series: [Int]? { seed == 0 ? nil : TaslakRNG.lat(seed, 24, base, jit, spikes) }
    }

    /// Taslak MON listesi (sıra, ad, süre, seri tohumları).
    static let demoMonitorList: [DemoMonitor] = [
        DemoMonitor(id: 1, name: "bekci.app", type: "http", target: "https://bekci.app", uptime: 100, seed: 3, base: 142, jit: 30, spikes: 0, downHours: []),
        DemoMonitor(id: 2, name: "api.kadir.app/v1/health", type: "http", target: "https://api.kadir.app/v1/health", uptime: 99.98, seed: 5, base: 88, jit: 18, spikes: 0, downHours: []),
        DemoMonitor(id: 3, name: "Sipariş takip portalı, yönetim girişi", type: "http", target: "https://portal.ornek-lojistik.com.tr/yonetim/giris", uptime: 99.98, seed: 7, base: 310, jit: 60, spikes: 0.08, downHours: []),
        DemoMonitor(id: 4, name: "IMAP SYNC", type: "tcp", target: "mail.serversystem.com.tr:143", uptime: 99.86, seed: 9, base: 41, jit: 8, spikes: 0, downHours: [9]),
        DemoMonitor(id: 5, name: "Fırlama AI llama-swap API", type: "http", target: "https://185.210.92.198:8443/v1/models", uptime: 100, seed: 11, base: 620, jit: 140, spikes: 0.1, downHours: []),
        DemoMonitor(id: 6, name: "mail.serversystem.com.tr:993", type: "tcp", target: "mail.serversystem.com.tr:993", uptime: 100, seed: 13, base: 57, jit: 10, spikes: 0, downHours: []),
        DemoMonitor(id: 7, name: "dns.kadir.app", type: "dns", target: "dns.kadir.app", uptime: 100, seed: 17, base: 12, jit: 4, spikes: 0, downHours: []),
        DemoMonitor(id: 8, name: "PostgreSQL yedek sunucusu", type: "postgres", target: "10.0.0.35:5432", uptime: 99.95, seed: 19, base: 9, jit: 3, spikes: 0, downHours: [17]),
        DemoMonitor(id: 9, name: "uptime.kadir.app durum sayfası", type: "http", target: "https://uptime.kadir.app/durum/kadir", uptime: 100, seed: 23, base: 96, jit: 20, spikes: 0, downHours: []),
        DemoMonitor(id: 10, name: "ntfy.kadir.app", type: "http", target: "https://ntfy.kadir.app", uptime: 100, seed: 29, base: 73, jit: 14, spikes: 0, downHours: []),
        DemoMonitor(id: 11, name: "coolify.kadir.app", type: "http", target: "https://coolify.kadir.app", uptime: 100, seed: 31, base: 210, jit: 40, spikes: 0, downHours: [], maint: true),
        DemoMonitor(id: 12, name: "Gece yedeği (push)", type: "push", target: "", uptime: 100, seed: 0, base: 0, jit: 0, spikes: 0, downHours: []),
        DemoMonitor(id: 13, name: "Windows kabul VM'i RDP", type: "tcp", target: "10.0.0.37:3389", uptime: nil, seed: 0, base: 0, jit: 0, spikes: 0, downHours: [], paused: true),
    ]

    static var demoMonitorNames: [(Int, String)] { demoMonitorList.map { ($0.id, $0.name) } }

    /// Kesinti kartı serileri (taslak p1, p2): son 30 denetim, kesintide nil.
    static func demoPings(_ id: Int) -> [Int?] {
        if id == 1 {
            let p1 = TaslakRNG.lat(41, 30, 150, 26)
            return p1.enumerated().map { $0.offset >= 12 ? nil : $0.element }
        }
        let p2: [Int] = [92, 95, 90, 98, 104, 99, 118, 131, 126, 140, 158, 171, 190, 214, 262, 305, 388, 420, 512, 640, 880, 1260, 1900, 2600]
        return p2.map { Optional($0) } + Array(repeating: nil, count: 6)
    }

    static func demoLocs(_ id: Int) -> [LocationDot] {
        if id == 1 {
            return [
                LocationDot(probeId: 1, name: "İstanbul", status: "down", pingMs: nil),
                LocationDot(probeId: 2, name: "Paris", status: "down", pingMs: nil),
                LocationDot(probeId: nil, name: L("demo.loc.main"), status: "up", pingMs: 142),
            ]
        }
        return [LocationDot(probeId: nil, name: L("demo.loc.main"), status: "down", pingMs: nil)]
    }

    init(scenario: Scenario, now: Int = DemoAPI.defaultNow) {
        self.scenario = scenario
        self.base = now
        let n = now
        func at(_ day: Int, _ h: Int, _ m: Int) -> Int { Self.at(n, day: day, h, m) }
        var inc: [Incident] = []
        func make(_ id: Int, _ kind: String, monitor: Int? = nil, server: (Int, String)? = nil,
                  start: Int, minutes: Int?, cause: String, ackedBy: String? = nil) -> Incident {
            let name = monitor.flatMap { id in Self.demoMonitorList.first { $0.id == id }?.name }
            return Incident(id: id, kind: kind, monitorId: monitor, monitorName: name,
                            serverId: server?.0, serverName: server?.1, startedAt: start,
                            resolvedAt: minutes.map { start + $0 * 60 } ?? 0,
                            cause: cause, title: nil, ackedAt: ackedBy == nil ? 0 : start + 60, ackedBy: ackedBy,
                            ackNote: nil, snoozedUntil: 0)
        }
        if scenario == .problem {
            inc.append(make(101, "monitor", monitor: 1, start: at(0, 14, 17), minutes: nil, cause: "HTTP 502, İstanbul ve Paris"))
            inc.append(make(102, "monitor", monitor: 2, start: at(0, 14, 31), minutes: nil, cause: "Zaman aşımı (10 sn)"))
            inc.append(make(103, "server_alert", server: (3, "CP Server"), start: at(0, 12, 25), minutes: nil, cause: "Disk %91, eşik %90"))
        }
        inc.append(make(98, "monitor", monitor: 4, start: at(0, 3, 8), minutes: 2, cause: "HTTP 503", ackedBy: "kadir"))
        inc.append(make(97, "monitor", monitor: 3, start: at(-6, 9, 4), minutes: 22, cause: "HTTP 500 Internal Server Error"))
        inc.append(make(96, "server_alert", server: (5, "Fırlama AI (L40S, 12 çekirdek)"), start: at(-2, 9, 12), minutes: 41, cause: "Bellek %94, eşik %90"))
        inc.append(make(95, "monitor", monitor: 8, start: at(-6, 11, 55), minutes: 95, cause: "Bağlantı reddedildi"))
        inc.append(make(94, "monitor", monitor: 6, start: at(-12, 22, 40), minutes: 7, cause: "TLS el sıkışması zaman aşımı"))
        inc.append(make(93, "monitor", monitor: 10, start: at(-27, 4, 15), minutes: 12, cause: "HTTP 504 Gateway Timeout"))
        // Elle açılmış, kapanmış olay: durum sayfasında yayınlanan güncellemelerle.
        let ms = at(-16, 10, 5)
        var manual = Incident(id: 92, kind: "manual", monitorId: 0, monitorName: "", serverId: nil, serverName: nil,
                              startedAt: ms, resolvedAt: ms + 50 * 60, cause: "",
                              title: "E-posta gönderiminde gecikme", ackedAt: 0, ackedBy: nil, ackNote: nil, snoozedUntil: 0)
        manual.pageId = 1; manual.pageTitle = "Kadir durum"; manual.severity = "major"; manual.state = "resolved"; manual.createdBy = "kadir"
        inc.append(manual)
        inc.sort { ($0.isOpen ? 1 : 0, $0.startedAt) > ($1.isOpen ? 1 : 0, $1.startedAt) }
        incidentsStore = inc
        updatesStore[92] = [
            IncidentUpdate(id: 3, time: ms + 50 * 60, state: "resolved", body: "Kuyruk boşaldı, gönderim olağan.", username: "kadir"),
            IncidentUpdate(id: 2, time: ms + 20 * 60, state: "identified", body: "Sağlayıcı tarafında hız sınırı; kuyruk yavaş boşalıyor.", username: "kadir"),
            IncidentUpdate(id: 1, time: ms, state: "investigating", body: "Bazı e-postalar 10 dakikaya kadar gecikiyor.", username: "kadir"),
        ]
        affectedStore[92] = [6]

        let problem = scenario == .problem
        func srv(_ id: Int, _ name: String, os: String, cores: Int, days: Int, cpuSeed: Int, cpuBase: Double, cpuJit: Double,
                 spikes: Double = 0, mem: Double, disk: Double, firing: Bool = false, upd: Int = 3) -> ServerItem {
            let cpu = TaslakRNG.lat(cpuSeed, 60, cpuBase, cpuJit, spikes).map { Double(min(100, max(0, $0))) }
            let total: Double = id == 3 ? 280e9 : 100e9
            return ServerItem(id: id, name: name, active: true, state: "online", lastSeenAt: n - 20, firing: firing ? ["disk"] : [],
                       firingDetail: firing ? [FiringAlert(metric: "disk", mount: "/", value: disk, threshold: 90, unit: "%", level: "warning")] : nil,
                       latest: ServerStats(cpu: cpu.last ?? cpuBase, load1: (cpu.last ?? cpuBase) / 40, memTotal: 16e9, memUsed: 16e9 * mem / 100,
                                           swapTotal: 0, swapUsed: 0, uptime: 86400 * days,
                                           disks: [DiskInfo(mount: "/", total: total, used: total * disk / 100)]),
                       host: ServerHost(hostname: name.lowercased().replacingOccurrences(of: " ", with: "-"), platform: os, kernel: "6.12.0", cores: cores, threads: cores),
                       security: ServerSecurity(updTotal: upd, updSecurity: id == 3 ? 4 : 0, rebootRequired: false,
                                                oldestSecurity: id == 3 ? n - 9 * 86400 : 0, fwActive: 1, avOk: -1),
                       inMaintenance: false, containerCount: 7, tempMax: nil, cpuHist: cpu,
                       diskForecast: id == 3 && problem
                           ? [DiskForecast(mount: "/", status: "growing", days: 6, perDay: 4.1e9, used: total * disk / 100, total: total)]
                           : [DiskForecast(mount: "/", status: "stable", days: nil, perDay: 0, used: total * disk / 100, total: total)])
        }
        serversStore = [
            srv(1, "uptime", os: "Debian 13", cores: 4, days: 31, cpuSeed: 71, cpuBase: 12, cpuJit: 8, mem: 41, disk: 38),
            srv(2, "sp-canli", os: "Ubuntu 24.04", cores: 4, days: 35, cpuSeed: 73, cpuBase: 22, cpuJit: 12, mem: 63, disk: 52),
            srv(3, "CP Server", os: "AlmaLinux 9.8", cores: 8, days: 47, cpuSeed: 75, cpuBase: 31, cpuJit: 18, spikes: 0.06,
                mem: 58, disk: problem ? 91 : 64, firing: problem, upd: 14),
            srv(4, "Coolify node2", os: "Ubuntu 24.04", cores: 4, days: 17, cpuSeed: 77, cpuBase: 47, cpuJit: 22, spikes: 0.05, mem: 72, disk: 44),
            srv(5, "Fırlama AI (L40S, 12 çekirdek)", os: "AlmaLinux 10.2", cores: 12, days: 9, cpuSeed: 79, cpuBase: 68, cpuJit: 30, spikes: 0.1, mem: 81, disk: 29),
            ServerItem(id: 6, name: "bekci-win", active: true, state: "waiting", lastSeenAt: 0, firing: nil, firingDetail: nil,
                       latest: nil, host: nil, security: nil, inMaintenance: false, containerCount: nil, tempMax: nil),
        ]
    }

    private var now: Int { base }

    func home() async throws -> Home {
        let open = incidentsStore.filter(\.isOpen)
        let downs = open.filter { $0.kind == "monitor" }
        let problems = downs.map {
            ProblemMonitor(id: $0.monitorId ?? 0, name: $0.monitorName ?? "", type: "http", status: 0, openIncidentId: $0.id,
                           pings: Self.demoPings($0.monitorId ?? 0), locStates: Self.demoLocs($0.monitorId ?? 0))
        }
        let badServers = serversStore.filter { !$0.firingList.isEmpty || $0.isOffline }.map {
            ProblemServer(id: $0.id, name: $0.name, state: $0.state, firing: $0.firingList, firingDetail: $0.firingDetail, lastSeenAt: $0.lastSeenAt)
        }
        let total = Self.demoMonitorList.count
        let summary = Summary(down: problems.count, up: total - 2 - problems.count, total: total, paused: 0, pending: 0,
                              maintenance: 1, incidents24h: problems.isEmpty ? 1 : 3, uptime24h: problems.isEmpty ? 99.98 : 99.21)
        var home = Home(time: now, summary: summary, openIncidents: open, problemMonitors: problems, problemMonitorsMore: false,
                        problemServers: badServers, maintenance: maintenanceStore)
        home.dial = demoDial(problem: !problems.isEmpty)
        let downIds = Set(problems.map(\.id))
        home.monitors = Self.demoMonitorList.map { m in
            let down = downIds.contains(m.id)
            let s = m.series
            let h: [Int?] = (0..<24).map { i in
                if down && i >= 23 { return nil }
                return s?[i]
            }
            let d: [Int] = (0..<24).map { i in (down && i >= 23) || m.downHours.contains(i) ? 1 : 0 }
            return HomeMonitor(id: m.id, name: m.name, type: m.type, status: down ? 0 : 1, active: !m.paused,
                               inMaintenance: m.maint, uptime24h: down ? (m.id == 1 ? 98.75 : 99.72) : m.uptime,
                               h: h, d: d, lastPing: down ? nil : s?.last)
        }
        return home
    }

    /// Taslak outer30 / mid24 (kesintide outer30p / mid24p).
    private func demoDial(problem: Bool) -> Dial {
        var h = Array(repeating: 0, count: 24)
        h[11] = 2
        var d = Array(repeating: 0, count: 30)
        for i in [11, 19, 26, 28] { d[i] = 2 }
        if problem { h[23] = 2; d[29] = 2 }
        return Dial(h24: h, d30: d, uptime24h: problem ? 99.21 : 99.98, uptime30d: problem ? 99.93 : 99.95, incidents30d: problem ? 6 : 4)
    }

    func panelInfo() async throws -> PanelInfo {
        var f = PanelInfo.Features()
        f.home = true; f.quickMaintenance = true; f.push = true; f.homeV2 = true; f.mobileMore = true
        f.mobileManage = true; f.confirmSig = true; f.manualIncident = true; f.serverManage = true
        return PanelInfo(app: "bekci", version: "1.11.0", panelId: "demo", mobileApi: 1, minAppApi: 1, features: f)
    }

    func more() async throws -> MoreInfo {
        let n = now
        // Taslak S.more: süren bakım (0 - 1,4 sa), iki planlı (9 - 9,5 ve 13 - 13,5 sa).
        let strip = [
            MoreInfo.Block(id: 1, title: "coolify.kadir.app sürüm yükseltme", start: n - 40 * 60, end: n + 44 * 60, ongoing: true),
            MoreInfo.Block(id: 2, title: "node2 çekirdek", start: n + 9 * 3600, end: n + 9 * 3600 + 1800, ongoing: false),
            MoreInfo.Block(id: 3, title: "DNS taşıma", start: n + 13 * 3600, end: n + 13 * 3600 + 1800, ongoing: false),
        ]
        // Kanal adları ve türleri ChannelsAPI.swift örnek listesiyle aynı (7. kanal kapalı).
        // 14 günlük toplam gönderim taslakla aynı; 4. gün başarısız gönderim var.
        let totals = [12, 4, 6, 30, 3, 5, 9, 14, 2, 4, 7, 22, 5, 8]
        let named = [("E-posta: ekip", "email"), ("ntfy telefon", "ntfy"), ("Telegram nöbet", "telegram"), ("Tarayıcı", "webpush"),
                     ("Slack #ops", "slack"), ("Webhook: olay kaydı", "webhook"), ("E-posta: müşteri", "email")]
        let channels = named.enumerated().map { i, nt in
            MoreInfo.Channel(id: i + 1, name: nt.0, type: nt.1, active: demoChannelActive[i + 1] ?? (i != 6),
                             sends14: totals.map { t in i == 6 ? 0 : i == 0 ? t - 5 * (t / 8) : t / 8 },
                             fails14: (0..<14).map { d in i == 2 && d == 3 ? 1 : 0 })
        }
        let probes = [
            MoreInfo.Probe(id: 1, name: "İstanbul", online: true, active: true, version: "1.10.0", outdated: false),
            MoreInfo.Probe(id: 2, name: "Paris", online: true, active: true, version: "1.10.0", outdated: false),
            MoreInfo.Probe(id: 3, name: "Frankfurt", online: true, active: true, version: demoProbeUpdated ? "1.10.0" : "1.9.0",
                           outdated: !demoProbeUpdated),
            // Taslak S.more: dört konum (panelin kendi konumu dahil, bağlantı matrisindeki düğüm 0).
            MoreInfo.Probe(id: 0, name: "Ana sunucu", online: true, active: true, version: "1.10.0", outdated: false),
        ]
        return MoreInfo(maint: .init(active: 1, planned: 2, strip: strip), tags: demoTagRows?.count ?? 9, probes: probes, statusPages: 3,
                        channels: channels, users: 4, auditLast: Self.at(n, 12, 41),
                        license: .init(active: true, plan: "Pro", daysLeft: 214, expires: nil))
    }

    func incidents(limit: Int) async throws -> [Incident] { Array(incidentsStore.prefix(limit)) }

    func incidentDetail(id: Int) async throws -> IncidentDetail {
        let synthetic = id >= 5000 ? demoMonitorIncidents((id - 5000) / 10).first { $0.id == id } : nil
        guard let inc = incidentsStore.first(where: { $0.id == id }) ?? synthetic else { throw BekciError.server("404") }
        if inc.isManual {
            let names = Dictionary(uniqueKeysWithValues: Self.demoMonitorNames)
            return IncidentDetail(incident: inc, monitor: nil, locations: [], events: [],
                                  updates: updatesStore[id] ?? [],
                                  affected: (affectedStore[id] ?? []).map { AffectedMonitor(id: $0, name: names[$0] ?? "#\($0)") })
        }
        let isMonitor = inc.kind == "monitor"
        let locations: [IncidentLocation]?
        if id == 101 {
            // Taslak S.incident: İstanbul ve Paris 502, ana sunucu 200 (142 ms).
            locations = [
                IncidentLocation(probeId: 1, name: "İstanbul", status: "down", message: "HTTP 502"),
                IncidentLocation(probeId: 2, name: "Paris", status: "down", message: "HTTP 502"),
                IncidentLocation(probeId: 0, name: L("demo.loc.main"), status: "up", message: "200, 142 ms"),
            ]
        } else if isMonitor {
            locations = [
                IncidentLocation(probeId: 0, name: L("demo.loc.main"), status: inc.isOpen ? "down" : "up",
                                 message: inc.isOpen ? inc.cause : "200"),
                IncidentLocation(probeId: 1, name: "İstanbul", status: "up", message: "200"),
                IncidentLocation(probeId: 2, name: "Paris", status: "up", message: "200"),
            ]
        } else { locations = nil }
        var events: [IncidentEvent] = [
            IncidentEvent(id: 2, time: inc.startedAt + 60, kind: "notify", location: nil, message: "e-posta, iPhone"),
            IncidentEvent(id: 1, time: inc.startedAt, kind: "down", location: nil, message: inc.cause),
        ]
        if !inc.isOpen { events.insert(IncidentEvent(id: 3, time: inc.resolvedAt, kind: "up", location: nil, message: ""), at: 0) }
        let m = Self.demoMonitorList.first { $0.id == inc.monitorId }
        let brief = isMonitor ? MonitorBrief(id: inc.monitorId ?? 0, name: inc.monitorName ?? "", type: m?.type ?? "http",
                                             target: m?.target ?? "", status: inc.isOpen ? 0 : 1, inMaintenance: false) : nil
        return IncidentDetail(incident: inc, monitor: brief, locations: locations, events: events)
    }

    func ack(incidentId: Int) async throws {
        if let i = incidentsStore.firstIndex(where: { $0.id == incidentId }) {
            incidentsStore[i].ackedAt = now
            incidentsStore[i].ackedBy = "kadir"
        }
    }

    func snooze(incidentId: Int, minutes: Int) async throws {
        if let i = incidentsStore.firstIndex(where: { $0.id == incidentId }) {
            incidentsStore[i].snoozedUntil = now + minutes * 60
        }
    }


    func createIncident(_ body: ManualIncidentBody) async throws -> Incident {
        nextIncidentId += 1
        let id = nextIncidentId
        var inc = Incident(id: id, kind: "manual", monitorId: 0, monitorName: "", serverId: nil, serverName: nil,
                           startedAt: now, resolvedAt: body.state == "resolved" ? now : 0, cause: "", title: body.title,
                           ackedAt: 0, ackedBy: nil, ackNote: nil, snoozedUntil: 0)
        inc.pageId = body.pageId; inc.pageTitle = "Kadir durum"; inc.severity = body.severity
        inc.state = body.state; inc.createdBy = "demo"
        incidentsStore.insert(inc, at: 0)
        affectedStore[id] = body.monitorIds
        nextUpdateId += 1
        updatesStore[id] = [IncidentUpdate(id: nextUpdateId, time: now, state: body.state, body: body.body, username: "demo")]
        return inc
    }

    func updateIncident(id: Int, _ body: ManualIncidentBody) async throws -> Incident {
        guard let i = incidentsStore.firstIndex(where: { $0.id == id && $0.isManual }) else { throw BekciError.server("404") }
        incidentsStore[i].title = body.title
        incidentsStore[i].severity = body.severity
        affectedStore[id] = body.monitorIds
        return incidentsStore[i]
    }

    func addIncidentUpdate(id: Int, state: String, body: String) async throws {
        guard let i = incidentsStore.firstIndex(where: { $0.id == id }) else { throw BekciError.server("404") }
        nextUpdateId += 1
        updatesStore[id, default: []].insert(IncidentUpdate(id: nextUpdateId, time: now, state: state, body: body, username: "demo"), at: 0)
        incidentsStore[i].state = state
        if incidentsStore[i].isManual {
            if state == "resolved" { if incidentsStore[i].isOpen { incidentsStore[i].resolvedAt = now } }
            else { incidentsStore[i].resolvedAt = 0 }
        }
    }

    func deleteIncident(id: Int, signer: ConfirmSigner?) async throws {
        incidentsStore.removeAll { $0.id == id && $0.isManual }
        updatesStore[id] = nil
        affectedStore[id] = nil
    }

    func statusPages() async throws -> [StatusPageBrief] {
        [StatusPageBrief(id: 1, title: "Kadir durum", slug: "kadir"), StatusPageBrief(id: 2, title: "Müşteri durumu", slug: "musteri")]
    }

    func servers() async throws -> [ServerItem] { serversStore }

    func serverInfo(id: Int) async throws -> ServerDetailInfo {
        let s = try await server(id: id)
        return ServerDetailInfo(item: s, alerts: [
            ServerAlertRule(metric: "cpu", threshold: 85, warnThreshold: 0, mount: "", active: true, firing: false),
            ServerAlertRule(metric: "mem", threshold: 90, warnThreshold: 0, mount: "", active: true, firing: false),
            ServerAlertRule(metric: "disk", threshold: 90, warnThreshold: 0, mount: "", active: true, firing: s.firingList.contains("disk")),
        ])
    }

    /// Taslak S.server: CPU lat(81,96,31,20,.06), bellek lat(83,96,58,6), disk 88,6 + i x 0,025 (+0,3 son çeyrek).
    func serverStats(id: Int, range: String) async throws -> ServerSeries {
        let s = try await server(id: id)
        let span = range == "1h" ? 3600 : range == "7d" ? 7 * 86400 : range == "30d" ? 30 * 86400 : 86400
        let n = range == "1h" ? 60 : 96, step = span / n
        let cpuBase = s.latest?.cpu ?? 20
        let memNow = s.latest?.memPct ?? 50, diskNow = s.latest?.diskPct ?? 40
        let cpu: [Int], mem: [Int]
        if id == 3 {
            cpu = TaslakRNG.lat(81, n, 31, 20, 0.06)
            mem = TaslakRNG.lat(83, n, 58, 6)
        } else {
            cpu = TaslakRNG.lat(81 + id * 2, n, cpuBase, max(4, cpuBase * 0.6), 0.04)
            mem = TaslakRNG.lat(83 + id * 2, n, memNow, 6)
        }
        let pts = (0..<n).map { i -> ServerSeriesPoint in
            let disk = id == 3 && range == "30d" && diskNow > 80
                ? 74 + Double(i) * 17 / Double(n - 1) + sin(Double(i) * 1.3) * 0.25
                : id == 3
                ? (diskNow > 80 ? 88.6 + Double(i) * 0.025 + (i > 70 ? 0.3 : 0) : diskNow - Double(n - 1 - i) * 0.004)
                : diskNow - Double(n - 1 - i) * 0.004
            return ServerSeriesPoint(t: now - (n - 1 - i) * step, cpu: Double(min(100, max(0, cpu[i]))),
                                     mem: Double(min(100, max(0, mem[i]))), disk: min(100, disk))
        }
        return ServerSeries(from: now - span, to: now, interval: step, points: pts)
    }

    func serverTimeline(id: Int) async throws -> [ServerTimelineEvent] {
        var ev: [ServerTimelineEvent] = []
        if id == 3 && scenario == .problem {
            ev.append(ServerTimelineEvent(time: Self.at(now, 12, 25), kind: "alert", subject: "disk /", level: "warning"))
        }
        ev.append(ServerTimelineEvent(time: Self.at(now, day: -1, 4, 2), kind: "reboot", subject: "", level: "info"))
        ev.append(ServerTimelineEvent(time: now - 3 * 86400, kind: "container_restarted", subject: "caddy", level: "info"))
        return ev
    }

    func serverSecurity(id: Int) async throws -> ServerSecurityDetail {
        let s = try? await server(id: id)
        let n = s?.security?.updTotal ?? 0
        let sec = s?.security?.updSecurity ?? 0
        let pk = (0..<n).map { ServerSecurityDetail.Package(name: "paket\($0)", security: $0 < sec, firstSeen: now - ($0 == 0 ? 9 : 2) * 86400) }
        return ServerSecurityDetail(receivedAt: now - 600, packages: pk)
    }

    func server(id: Int) async throws -> ServerItem {
        guard let s = serversStore.first(where: { $0.id == id }) else { throw BekciError.server("404") }
        return s
    }

    func monitors() async throws -> [MonitorItem] {
        let open = incidentsStore.filter { $0.isOpen && $0.kind == "monitor" }
        return Self.demoMonitorList.map { m in
            let inc = open.first { $0.monitorId == m.id }
            let down = inc != nil
            return MonitorItem(id: m.id, name: m.name, type: m.type, active: !m.paused, status: down ? 0 : 1,
                               uptime24h: down ? (m.id == 1 ? 98.75 : 99.72) : m.uptime,
                               pings: down ? [-1] : m.series.map { [$0.last ?? 0] },
                               inMaintenance: m.maint, openIncidentId: inc?.id, tags: Self.demoTags(m.id),
                               target: m.target)
        }
    }

    static func demoTags(_ id: Int) -> [MonitorTagRef] {
        var t: [MonitorTagRef] = []
        if [1, 2, 3, 9, 10, 11].contains(id) { t.append(MonitorTagRef(id: 1, name: "Web", value: nil)) }
        if [4, 6].contains(id) { t.append(MonitorTagRef(id: 2, name: "E-posta", value: nil)) }
        if [5, 7, 8, 12, 13].contains(id) { t.append(MonitorTagRef(id: 3, name: "Altyapı", value: nil)) }
        return t
    }

    /// İzleyicinin 24 saatlik serisinden saate göre yanıt süresi (ekran görüntüleri için kararlı).
    private static func demoPing(_ id: Int, _ t: Int) -> Int {
        guard let m = demoMonitorList.first(where: { $0.id == id }), m.seed != 0 else { return 0 }
        let s = TaslakRNG.lat(m.seed + 1000, 96, m.base, m.jit, m.spikes)
        return s[((t / 900) % 96 + 96) % 96]
    }

    func monitor(id: Int) async throws -> MonitorDetail {
        guard let m = try await monitors().first(where: { $0.id == id }),
              let dm = Self.demoMonitorList.first(where: { $0.id == id }) else { throw BekciError.notFound }
        let down = m.status == MonitorStatus.down
        let median = id == 3 ? 312 : Int(dm.base)
        let locs: [LocationDot]
        if down {
            locs = Self.demoLocs(id)
        } else {
            locs = [
                LocationDot(probeId: 1, name: "İstanbul", status: "up", pingMs: id == 3 ? 38 : max(1, Int(dm.base * 0.3))),
                LocationDot(probeId: 2, name: "Paris", status: "up", pingMs: id == 3 ? 96 : max(2, Int(dm.base * 0.7))),
                LocationDot(probeId: nil, name: L("demo.loc.main"), status: "up", pingMs: median),
            ]
        }
        let info = MonitorInfo(id: m.id, name: m.name, type: m.type, active: m.active ?? true, status: m.status,
                               target: m.target, interval: 60, inMaintenance: m.inMaintenance ?? false,
                               openIncidentId: m.openIncidentId, locStates: dm.paused ? [] : locs, tags: m.tags ?? [])
        let since = incidentsStore.first { $0.isOpen && $0.monitorId == id }?.startedAt
        return MonitorDetail(monitor: info, uptime24h: m.uptime24h, uptime7d: down ? 99.71 : (id == 3 ? 99.91 : 99.94),
                             uptime30d: down ? 99.88 : 99.96, avgPing24h: dm.paused ? nil : median, openIncidentSince: since)
    }

    /// Son 7 gün: 42 adet 4 saatlik dilim; taslakta 37. dilim kesinti, 12 ve 38 yavaşlama.
    func seriesHourly(monitorId: Int, range: String) async throws -> HourlySeries {
        let hours = range == "30d" ? 720 : 168
        let end = now - now % 3600
        let open = incidentsStore.first { $0.isOpen && $0.monitorId == monitorId }
        let start = end - (hours - 1) * 3600
        let past = incidentsStore.filter { !$0.isOpen && $0.monitorId == monitorId }
            + demoMonitorIncidents(monitorId)
        var pts: [HourBucket] = []
        for k in 0..<hours {
            let t = start + k * 3600
            var down = 0
            for p in past where p.startedAt < t + 3600 && p.resolvedAt > t {
                down = max(down, p.kind == "degraded" ? 1 : 2)
            }
            if let o = open, t + 3600 > o.startedAt { down = 12 }
            pts.append(HourBucket(t: t, up: 12 - min(down, 12), down: down,
                                  ping: down >= 12 ? -1 : Self.demoPing(monitorId, t)))
        }
        return HourlySeries(points: pts, p95: monitorId == 3 ? 420 : nil)
    }

    private func demoMonitorIncidents(_ id: Int) -> [Incident] {
        guard id == 3, let m = Self.demoMonitorList.first(where: { $0.id == id }) else { return [] }
        func make(_ k: Int, _ kind: String, start: Int, minutes: Int, cause: String) -> Incident {
            Incident(id: 5000 + id * 10 + k, kind: kind, monitorId: id, monitorName: m.name, serverId: nil, serverName: nil,
                     startedAt: start, resolvedAt: start + minutes * 60, cause: cause, title: nil,
                     ackedAt: start + 60, ackedBy: "kadir", ackNote: nil, snoozedUntil: 0)
        }
        // Taslak S.monitor: bu gece 03:10 (2 dk) ve 30 Kasım 21:40 (11 dk, yavaş yanıt).
        return [
            make(1, "monitor", start: Self.at(now, 3, 10), minutes: 2, cause: "HTTP 503 Service Unavailable"),
            make(2, "degraded", start: Self.at(now, day: -3, 21, 40), minutes: 11, cause: L("demo.slow")),
        ]
    }

    func monitorIncidents(monitorId: Int) async throws -> [Incident] {
        let own = incidentsStore.filter { $0.monitorId == monitorId }
        return Array((own + demoMonitorIncidents(monitorId)).prefix(5))
    }

    /// 24 saat, 15 dakikalık 96 nokta (taslak S.monitor: lat(57,96,305,70,.05), 44-45 yavaşlama, 52 kesinti).
    /// Açık olayda son 65 dakika dakikalık (taslak S.incident: lat(61,65,148,26), 47'den sonra kesinti).
    func series24h(monitorId: Int) async throws -> [SeriesPoint] {
        let dm = Self.demoMonitorList.first { $0.id == monitorId }
        guard let dm, dm.seed != 0 else { return [] }
        let open = incidentsStore.first { $0.isOpen && $0.monitorId == monitorId }
        let step = 900
        let first = now - 95 * step
        var v = monitorId == 3 ? TaslakRNG.lat(57, 96, 305, 70, 0.05) : TaslakRNG.lat(dm.seed + 1000, 96, dm.base, dm.jit, dm.spikes)
        if monitorId == 3 { v[44] = 980; v[45] = 760 }
        var pts: [SeriesPoint] = []
        let minuteFrom = open != nil ? now - 64 * 60 : Int.max
        for i in 0..<96 {
            let t = first + i * step
            if t >= minuteFrom { break }
            let down = (monitorId == 3 && i == 52) || dm.downHours.contains(i / 4)
            pts.append(SeriesPoint(t: t, s: down ? 0 : 1, p: down ? -1 : v[i]))
        }
        if let o = open {
            let w = monitorId == 1 ? TaslakRNG.lat(61, 65, 148, 26) : TaslakRNG.lat(dm.seed + 2000, 65, dm.base, dm.jit)
            for j in 0..<65 {
                let t = minuteFrom + j * 60
                let down = t >= o.startedAt
                pts.append(SeriesPoint(t: t, s: down ? 0 : 1, p: down ? -1 : w[j]))
            }
        }
        return pts
    }

    func quickMaintenance(minutes: Int, title: String) async throws {
        nextMaintenanceId += 1
        maintenanceStore.append(MaintenanceItem(id: nextMaintenanceId, title: title, status: "active",
                                                nextEnd: now + minutes * 60, allMonitors: true))
    }

    func endMaintenance(id: Int) async throws {
        maintenanceStore.removeAll { $0.id == id }
        if let i = demoMaint?.firstIndex(where: { $0.id == id }) { demoMaint?[i].status = "ended" }
    }
    func registerPush(token: String, env: String, locale: String) async throws {}
    func registerActivity(token: String, env: String, type: String, incidentId: Int?) async throws {}
    func revokeDevice(id: Int) async throws {}

    // Erişim düzeyi ve Face ID onayı (520/521): örnek cihazlar, eylemler cihazda kalır.
    func mobileDevices() async throws -> [MobileDeviceItem] {
        let n = Int(Date().timeIntervalSince1970)
        return [
            MobileDeviceItem(id: 0, name: "iPhone", platform: "ios", appVersion: "1.0", username: "demo", manage: true,
                             confirmKeyAt: n - 86400 * 3, createdAt: n - 86400 * 30, lastUsedAt: n, revokedAt: 0, current: true, access: "manage"),
            MobileDeviceItem(id: 2, name: "iPad Pro", platform: "ios", appVersion: "1.0", username: "demo", manage: false,
                             confirmKeyAt: n - 86400 * 20, createdAt: n - 86400 * 60, lastUsedAt: n - 3600 * 5, revokedAt: 0, current: false, access: "respond"),
            MobileDeviceItem(id: 3, name: "iPhone SE", platform: "ios", appVersion: "0.9", username: "demo", manage: false,
                             confirmKeyAt: 0, createdAt: n - 86400 * 120, lastUsedAt: n - 86400 * 12, revokedAt: 0, current: false, access: "watch"),
        ]
    }

    func revokeOtherDevice(id: Int, signer: ConfirmSigner?) async throws {}

    func setManage(on: Bool, password: String, signer: ConfirmSigner?) async throws -> MobileDeviceItem? {
        var d = (try await mobileDevices())[0]
        d.manage = on
        d.access = on ? "manage" : "respond"
        return d
    }

    func registerConfirmKey(key: String, password: String) async throws {}
}

// MARK: İzleyici formu (örnek)

extension DemoAPI: MonitorFormAPI {
    func monitorEdit(id: Int) async throws -> MonitorEditData {
        if let d = formStore[id] { return d }
        guard let m = try await monitors().first(where: { $0.id == id }) else { throw BekciError.notFound }
        let type = m.type ?? "http"
        var cfg: [String: Any] = [:]
        let target = m.target ?? m.name
        switch type {
        case "http":
            cfg = ["url": target, "method": "GET", "accepted_codes": ["200-299"], "headers": "Accept: text/html",
                   "keyword": ""]
        case "tcp":
            let parts = target.split(separator: ":")
            cfg = ["host": String(parts.first ?? ""), "port": Int(parts.last ?? "") ?? 22]
        case "ping": cfg = ["host": target, "count": 3]
        case "dns": cfg = ["host": target, "record_type": "A", "server": "1.1.1.1", "expected": ""]
        case "postgres": cfg = ["dsn": "••••", "query": "select 1"]
        case "redis": cfg = ["host": "127.0.0.1", "port": 6379]
        default: break
        }
        // Sipariş takip portalı ekran görüntüsü örneği: uzun ad ve uzun adres taşmamalı.
        let name = m.name
        return MonitorEditData(id: id, name: name, type: type, interval: 60, timeout: 10, retryInterval: 60, maxRetries: 2,
                               resendEvery: 0, upsideDown: false, slowMs: id == 3 ? 1500 : 0, target: target, config: cfg,
                               notificationIds: [1, 2], tags: m.tags ?? [],
                               locations: LocationSetup(includeLocal: true, probeIds: [1, 2], downWhen: "majority", notifyPartial: false))
    }

    func channelOptions() async throws -> [ChannelOption] {
        [ChannelOption(id: 1, name: L("demo.channel.mail"), type: "email", isDefault: true, active: true),
         ChannelOption(id: 2, name: L("demo.channel.phone"), type: "ios", isDefault: true, active: true),
         ChannelOption(id: 3, name: L("demo.channel.telegram"), type: "telegram", isDefault: false, active: true)]
    }

    func probeOptions() async throws -> [ProbeOption] {
        [ProbeOption(id: 1, name: "İstanbul", active: true), ProbeOption(id: 2, name: "Paris", active: true),
         ProbeOption(id: 3, name: "Frankfurt", active: true)]
    }

    func tagOptions() async throws -> [TagOption] {
        // Etiketler ekranıyla (541) aynı liste.
        try await tags().map { TagOption(id: $0.id, name: $0.name, color: $0.color) }
    }

    func saveMonitor(id: Int?, body: MonitorSaveBody) async throws -> Int {
        let f = body.fields
        let mid: Int
        var d: MonitorEditData
        if let id {
            mid = id
            d = try await monitorEdit(id: id)
        } else {
            nextMonitorId += 1
            mid = nextMonitorId
            d = MonitorEditData(id: mid, name: "", type: (f["type"] as? String) ?? "http", interval: 60, timeout: 10,
                                retryInterval: 60, maxRetries: 0, resendEvery: 0, upsideDown: false, slowMs: 0, target: "",
                                config: [:], notificationIds: [], tags: [], locations: nil)
        }
        d.name = (f["name"] as? String) ?? d.name
        d.interval = (f["interval"] as? Int) ?? d.interval
        d.timeout = (f["timeout"] as? Int) ?? d.timeout
        if let c = f["config"] as? [String: Any] { d.config.merge(c) { _, new in new } }
        if let n = f["notification_ids"] as? [Int] { d.notificationIds = n }
        if d.name.count > 100 { throw BekciError.server(L("form.err.nameLong")) }
        formStore[mid] = d
        return mid
    }

    func setMonitorTags(id: Int, tags: [MonitorTagRef]) async throws { formStore[id]?.tags = tags }

    func setMonitorLocations(id: Int, setup: LocationSetup) async throws { formStore[id]?.locations = setup }
}
