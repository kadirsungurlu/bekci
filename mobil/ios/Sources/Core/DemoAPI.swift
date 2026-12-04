import Foundation

/// Örnek panel: bellekte sahte veri, ağ yok. Giriş ekranındaki "Örnek paneli dene" ve App Review için.
/// Eylemler (onay, erteleme, bakım) bellekte çalışır, böylece her akış denenebilir.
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

    init(scenario: Scenario, now: Int = Int(Date().timeIntervalSince1970)) {
        self.scenario = scenario
        self.base = now
        let n = now
        var inc: [Incident] = []
        func make(_ id: Int, _ kind: String, monitor: (Int, String)? = nil, server: (Int, String)? = nil,
                  start: Int, end: Int, cause: String) -> Incident {
            Incident(id: id, kind: kind, monitorId: monitor?.0, monitorName: monitor?.1,
                     serverId: server?.0, serverName: server?.1, startedAt: start, resolvedAt: end,
                     cause: cause, title: nil, ackedAt: 0, ackedBy: nil, ackNote: nil, snoozedUntil: 0)
        }
        if scenario == .problem {
            inc.append(make(101, "monitor", monitor: (1, "bekci.app"), start: n - 18 * 60, end: 0, cause: "HTTP 502 Bad Gateway"))
            inc.append(make(102, "monitor", monitor: (2, "api.kadir.app"), start: n - 4 * 60, end: 0, cause: "Zaman aşımı (10 sn)"))
            inc.append(make(103, "server_alert", server: (3, "CP Server"), start: n - 5 * 3600, end: 0, cause: "disk %91"))
        }
        inc.append(make(98, "monitor", monitor: (1, "bekci.app"), start: n - 9 * 3600, end: n - 9 * 3600 + 120, cause: "Bağlantı reddedildi"))
        inc.append(make(97, "server_alert", server: (3, "CP Server"), start: n - 14 * 3600, end: n - 13 * 3600, cause: "disk %91"))
        inc.append(make(95, "monitor", monitor: (5, "mail.kadir.app"), start: n - 30 * 3600, end: n - 30 * 3600 + 14 * 60, cause: "SMTP 421"))
        inc.append(make(90, "server_alert", server: (4, "Coolify node2"), start: n - 2 * 86400 - 3600, end: n - 2 * 86400, cause: "bellek %95"))
        inc.append(make(84, "monitor", monitor: (7, "panel.kadir.app"), start: n - 5 * 86400, end: n - 5 * 86400 + 600, cause: "HTTP 503"))
        // Elle açılmış, kapanmış olay: durum sayfasında yayınlanan güncellemelerle.
        var manual = Incident(id: 92, kind: "manual", monitorId: 0, monitorName: "", serverId: nil, serverName: nil,
                              startedAt: n - 3 * 86400, resolvedAt: n - 3 * 86400 + 50 * 60, cause: "",
                              title: "E-posta gönderiminde gecikme", ackedAt: 0, ackedBy: nil, ackNote: nil, snoozedUntil: 0)
        manual.pageId = 1; manual.pageTitle = "Kadir durum"; manual.severity = "major"; manual.state = "resolved"; manual.createdBy = "demo"
        inc.append(manual)
        inc.sort { ($0.isOpen ? 1 : 0, $0.startedAt) > ($1.isOpen ? 1 : 0, $1.startedAt) }
        incidentsStore = inc
        updatesStore[92] = [
            IncidentUpdate(id: 3, time: n - 3 * 86400 + 50 * 60, state: "resolved", body: "Kuyruk boşaldı, gönderim olağan.", username: "demo"),
            IncidentUpdate(id: 2, time: n - 3 * 86400 + 20 * 60, state: "identified", body: "Sağlayıcı tarafında hız sınırı; kuyruk yavaş boşalıyor.", username: "demo"),
            IncidentUpdate(id: 1, time: n - 3 * 86400, state: "investigating", body: "Bazı e-postalar 10 dakikaya kadar gecikiyor.", username: "demo"),
        ]
        affectedStore[92] = [5]

        func srv(_ id: Int, _ name: String, state: String = "online", seen: Int = 20, cpu: Double, mem: Double, disk: Double, firing: [String] = []) -> ServerItem {
            ServerItem(id: id, name: name, active: true, state: state, lastSeenAt: n - seen, firing: firing,
                       firingDetail: firing.contains("disk") ? [FiringAlert(metric: "disk", mount: "/", value: disk, threshold: 90, unit: "%", level: "critical")] : nil,
                       latest: ServerStats(cpu: cpu, load1: cpu / 40, memTotal: 8_000_000_000, memUsed: 8_000_000_000 * mem / 100,
                                           swapTotal: 0, swapUsed: 0, uptime: 86400 * 41,
                                           disks: [DiskInfo(mount: "/", total: 100_000_000_000, used: 100_000_000_000 * disk / 100)]),
                       host: ServerHost(hostname: name.lowercased().replacingOccurrences(of: " ", with: "-"), platform: "ubuntu 24.04", kernel: "6.8.0", cores: 4, threads: 8),
                       security: ServerSecurity(updTotal: id == 3 ? 14 : 6, updSecurity: 2, rebootRequired: false, oldestSecurity: n - 9 * 86400, fwActive: 1, avOk: -1),
                       inMaintenance: false, containerCount: 7, tempMax: nil,
                       cpuHist: Self.demoCPU(id, base: cpu, count: 60),
                       diskForecast: (id == 3 && scenario == .problem)
                           ? [DiskForecast(mount: "/", status: "growing", days: 6, perDay: 4.1e9, used: 91e9, total: 100e9)]
                           : [DiskForecast(mount: "/", status: "stable", days: nil, perDay: 0, used: disk * 1e9, total: 100e9)])
        }
        serversStore = [
            srv(1, "uptime", cpu: 12, mem: 41, disk: 38),
            srv(2, "sp-canli", cpu: 22, mem: 63, disk: 52),
            srv(3, "CP Server", cpu: 31, mem: 58, disk: scenario == .problem ? 91 : 64, firing: scenario == .problem ? ["disk"] : []),
            srv(4, "Coolify node2", cpu: 47, mem: 72, disk: 44),
            ServerItem(id: 6, name: "yeni-sunucu", active: true, state: "waiting", lastSeenAt: 0, firing: nil, firingDetail: nil,
                       latest: nil, host: nil, security: nil, inMaintenance: false, containerCount: nil, tempMax: nil),
            srv(5, "agent", cpu: 8, mem: 35, disk: 29),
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
        let total = 14
        let summary = Summary(down: problems.count, up: total - 1 - problems.count, total: total, paused: 1, pending: 0,
                              maintenance: maintenanceStore.count, incidents24h: 3, uptime24h: 99.4)
        var home = Home(time: now, summary: summary, openIncidents: open, problemMonitors: problems, problemMonitorsMore: false,
                        problemServers: badServers, maintenance: maintenanceStore)
        home.dial = demoDial(problem: !problems.isEmpty)
        home.monitors = try await monitors().map { m in
            let down = m.status == 0
            let active = m.active ?? true
            let h: [Int?] = (0..<24).map { i in
                if down && i >= 23 { return nil }
                return active ? 110 + m.id * 7 + Int(28 * sin(Double(i + m.id) * 0.7)) + (i == 21 - m.id % 5 ? 140 : 0) : nil
            }
            let d: [Int] = (0..<24).map { i in (down && i >= 23) || (m.id == 5 && i == 20) ? 1 : 0 }
            return HomeMonitor(id: m.id, name: m.name, type: m.type, status: m.status, active: active,
                               inMaintenance: m.inMaintenance ?? false, uptime24h: m.uptime24h, h: h, d: d, lastPing: m.pings?.last)
        }
        return home
    }

    private func demoDial(problem: Bool) -> Dial {
        var h = Array(repeating: 0, count: 24)
        h[20] = 1
        var d = Array(repeating: 0, count: 30)
        for i in [4, 11, 19, 26] { d[i] = 1 }
        if problem { h[23] = 2; h[18] = 1; d[29] = 2 }
        return Dial(h24: h, d30: d, uptime24h: problem ? 98.61 : 99.95, uptime30d: 99.97, incidents30d: problem ? 5 : 4)
    }

    static func demoPings(_ id: Int) -> [Int?] {
        if id == 1 { return (0..<30).map { $0 >= 12 ? nil : 150 + ($0 * 37) % 23 } }
        return (0..<30).map { $0 >= 24 ? nil : 92 + Int(pow(Double($0), 2.2)) }
    }

    static func demoLocs(_ id: Int) -> [LocationDot] {
        let failParis = id == 1
        return [
            LocationDot(probeId: nil, name: L("demo.loc.main"), status: "down", pingMs: nil),
            LocationDot(probeId: 1, name: "İstanbul", status: "down", pingMs: nil),
            LocationDot(probeId: 2, name: "Paris", status: failParis ? "down" : "up", pingMs: failParis ? nil : 48),
        ]
    }

    func panelInfo() async throws -> PanelInfo {
        var f = PanelInfo.Features()
        f.home = true; f.quickMaintenance = true; f.push = true; f.homeV2 = true; f.mobileMore = true
        f.mobileManage = true; f.confirmSig = true; f.manualIncident = true; f.serverManage = true
        return PanelInfo(app: "bekci", version: "1.11.0", panelId: "demo", mobileApi: 1, minAppApi: 1, features: f)
    }

    func more() async throws -> MoreInfo {
        let n = now
        let strip = [
            MoreInfo.Block(id: 1, title: "Postgres yükseltme", start: n - 40 * 60, end: n + 20 * 60, ongoing: true),
            MoreInfo.Block(id: 2, title: "node2 çekirdek", start: n + 5 * 3600, end: n + 6 * 3600, ongoing: false),
            MoreInfo.Block(id: 3, title: "DNS taşıma", start: n + 9 * 3600, end: n + 10 * 3600 + 1800, ongoing: false),
        ]
        // Kanal adları ve türleri ChannelsAPI.swift örnek listesiyle aynı (7. kanal kapalı).
        let named = [("E-posta: ekip", "email"), ("ntfy telefon", "ntfy"), ("Telegram nöbet", "telegram"), ("Tarayıcı", "webpush"),
                     ("Slack #ops", "slack"), ("Webhook: olay kaydı", "webhook"), ("E-posta: müşteri", "email")]
        let channels = named.enumerated().map { i, nt in
            MoreInfo.Channel(id: i + 1, name: nt.0, type: nt.1, active: demoChannelActive[i + 1] ?? (i != 6),
                             sends14: (0..<14).map { d in i == 6 ? 0 : [3, 5, 2, 8, 4, 6, 3, 9, 5, 4, 7, 3, 6, 5][d] + (i + d) % 2 },
                             fails14: (0..<14).map { d in i == 2 && d == 9 ? 1 : 0 })
        }
        let probes = [
            MoreInfo.Probe(id: 1, name: "İstanbul", online: true, active: true, version: "1.10.0", outdated: false),
            MoreInfo.Probe(id: 2, name: "Paris", online: true, active: true, version: "1.10.0", outdated: false),
            MoreInfo.Probe(id: 3, name: "Frankfurt", online: true, active: true, version: demoProbeUpdated ? "1.10.0" : "1.9.0",
                           outdated: !demoProbeUpdated),
        ]
        return MoreInfo(maint: .init(active: 1, planned: 2, strip: strip), tags: demoTagRows?.count ?? 9, probes: probes, statusPages: 3,
                        channels: channels, users: 4, auditLast: n - 1840,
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
        let locations: [IncidentLocation]? = isMonitor ? [
            IncidentLocation(probeId: 1, name: "İstanbul", status: inc.isOpen ? "down" : "up", message: inc.isOpen ? inc.cause : "200"),
            IncidentLocation(probeId: 2, name: "Paris", status: inc.isOpen ? "down" : "up", message: inc.isOpen ? inc.cause : "200"),
            IncidentLocation(probeId: 0, name: "Ana sunucu", status: "up", message: "200"),
        ] : nil
        var events: [IncidentEvent] = [
            IncidentEvent(id: 2, time: inc.startedAt + 60, kind: "notify", location: nil, message: "e-posta, ios"),
            IncidentEvent(id: 1, time: inc.startedAt, kind: "down", location: nil, message: inc.cause),
        ]
        if !inc.isOpen { events.insert(IncidentEvent(id: 3, time: inc.resolvedAt, kind: "up", location: nil, message: ""), at: 0) }
        let brief = isMonitor ? MonitorBrief(id: inc.monitorId ?? 0, name: inc.monitorName ?? "", type: "http",
                                             target: "https://\(inc.monitorName ?? "")", status: inc.isOpen ? 0 : 1, inMaintenance: false) : nil
        return IncidentDetail(incident: inc, monitor: brief, locations: locations, events: events)
    }

    func ack(incidentId: Int) async throws {
        if let i = incidentsStore.firstIndex(where: { $0.id == incidentId }) {
            incidentsStore[i].ackedAt = now
            incidentsStore[i].ackedBy = "demo"
        }
    }

    func snooze(incidentId: Int, minutes: Int) async throws {
        if let i = incidentsStore.firstIndex(where: { $0.id == incidentId }) {
            incidentsStore[i].snoozedUntil = now + minutes * 60
        }
    }

    static let demoMonitorNames: [(Int, String)] = [(1, "bekci.app"), (2, "api.kadir.app"), (5, "mail.kadir.app"), (7, "panel.kadir.app")]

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

    /// Sunucu için kararlı, gürültülü CPU çizgisi (ara sıra tepe).
    static func demoCPU(_ id: Int, base: Double, count: Int) -> [Double] {
        var v = base, out: [Double] = []
        for i in 0..<count {
            let r = Double((i * 37 + id * 101) % 97) / 97 - 0.5
            v = v * 0.7 + (base + r * base * 0.6) * 0.3
            var x = v
            if (i + id * 7) % 23 == 0 { x += base * 0.9 }
            out.append(min(100, max(0, (x * 10).rounded() / 10)))
        }
        return out
    }

    func serverInfo(id: Int) async throws -> ServerDetailInfo {
        let s = try await server(id: id)
        return ServerDetailInfo(item: s, alerts: [
            ServerAlertRule(metric: "cpu", threshold: 85, warnThreshold: 0, mount: "", active: true, firing: false),
            ServerAlertRule(metric: "mem", threshold: 90, warnThreshold: 0, mount: "", active: true, firing: false),
            ServerAlertRule(metric: "disk", threshold: 90, warnThreshold: 0, mount: "", active: true, firing: s.firingList.contains("disk")),
        ])
    }

    func serverStats(id: Int, range: String) async throws -> ServerSeries {
        let s = try await server(id: id)
        let span = range == "1h" ? 3600 : range == "7d" ? 7 * 86400 : 86400
        let n = range == "1h" ? 60 : 96, step = span / n
        let cpu = Self.demoCPU(id, base: s.latest?.cpu ?? 20, count: n)
        let memNow = s.latest?.memPct ?? 50, diskNow = s.latest?.diskPct ?? 40
        let mem = Self.demoCPU(id + 40, base: memNow, count: n).map { memNow + ($0 - memNow) * 0.15 }
        let pts = (0..<n).map { i -> ServerSeriesPoint in
            // Disk yavaşça dolar; son çeyrekte küçük sıçrama.
            let disk = diskNow - Double(n - 1 - i) * (diskNow > 80 ? 0.025 : 0.004) * Double(step) / 900 + (i > n * 3 / 4 ? 0.3 : 0)
            return ServerSeriesPoint(t: now - (n - 1 - i) * step, cpu: cpu[i], mem: mem[i], disk: min(100, disk))
        }
        return ServerSeries(from: now - span, to: now, interval: step, points: pts)
    }

    func serverTimeline(id: Int) async throws -> [ServerTimelineEvent] {
        var ev: [ServerTimelineEvent] = []
        if id == 3 && scenario == .problem {
            ev.append(ServerTimelineEvent(time: now - 2 * 3600 - 600, kind: "alert", subject: "disk /", level: "warning"))
        }
        ev.append(ServerTimelineEvent(time: now - 86400 - 5 * 3600, kind: "reboot", subject: "", level: "info"))
        ev.append(ServerTimelineEvent(time: now - 3 * 86400, kind: "container_restarted", subject: "caddy", level: "info"))
        return ev
    }

    func serverSecurity(id: Int) async throws -> ServerSecurityDetail {
        let n = (try? await server(id: id))?.security?.updTotal ?? 0
        let pk = (0..<n).map { ServerSecurityDetail.Package(name: "paket\($0)", security: $0 < 2, firstSeen: now - ($0 == 0 ? 9 : 2) * 86400) }
        return ServerSecurityDetail(receivedAt: now - 600, packages: pk)
    }

    func server(id: Int) async throws -> ServerItem {
        guard let s = serversStore.first(where: { $0.id == id }) else { throw BekciError.server("404") }
        return s
    }

    func monitors() async throws -> [MonitorItem] {
        let down = Set(incidentsStore.filter { $0.isOpen && $0.kind == "monitor" }.compactMap(\.monitorId))
        let names = ["bekci.app", "api.kadir.app", "durum.kadir.app", "dns.kadir.app", "mail.kadir.app", "smtp.kadir.app",
                     "panel.kadir.app", "uptime.kadir.app", "node2 ping", "cp ssh", "Postgres", "Redis", "ntfy", "Yedek push"]
        return names.enumerated().map { i, name in
            let id = i + 1
            let isDown = down.contains(id)
            let inc = incidentsStore.first { $0.isOpen && $0.monitorId == id }
            return MonitorItem(id: id, name: name, type: Self.demoType(id), active: id != 13, status: isDown ? 0 : 1,
                               uptime24h: isDown ? 97.8 : 100 - Double(i % 3) * 0.05, pings: [120 + i * 9],
                               inMaintenance: false, openIncidentId: inc?.id, tags: Self.demoTags(id),
                               target: Self.demoTarget(id, name))
        }
    }

    static func demoType(_ id: Int) -> String {
        switch id {
        case 4: return "dns"
        case 5, 6: return "tcp"
        case 9: return "ping"
        case 10: return "tcp"
        case 11: return "postgres"
        case 12: return "redis"
        case 14: return "push"
        default: return "http"
        }
    }

    static func demoTarget(_ id: Int, _ name: String) -> String {
        switch demoType(id) {
        case "http": return id == 7 ? "https://panel.kadir.app/yonetim/giris?kaynak=bekci-izleme" : "https://\(name)"
        case "tcp": return "\(name):\(id == 5 ? 993 : id == 6 ? 587 : 22)"
        case "ping": return "node2.kadir.app"
        default: return name
        }
    }

    static func demoTags(_ id: Int) -> [MonitorTagRef] {
        var t: [MonitorTagRef] = []
        if [1, 2, 3, 7, 8].contains(id) { t.append(MonitorTagRef(id: 1, name: "Web", value: nil)) }
        if [5, 6].contains(id) { t.append(MonitorTagRef(id: 2, name: "E-posta", value: nil)) }
        if [9, 10, 11, 12].contains(id) { t.append(MonitorTagRef(id: 3, name: "Altyapı", value: nil)) }
        return t
    }

    /// İzleyicinin temel yanıt süresi ve saate bağlı dalgalanma (ekran görüntüleri için kararlı).
    private static func demoPing(_ id: Int, _ t: Int) -> Int {
        let hour = Double(t % 86400) / 3600
        return 110 + id * 13 + Int(38 * sin(hour * 0.55 + Double(id))) + Int(9 * sin(Double(t / 300) * 1.7))
    }

    func monitor(id: Int) async throws -> MonitorDetail {
        guard let m = try await monitors().first(where: { $0.id == id }) else { throw BekciError.notFound }
        let down = m.status == MonitorStatus.down
        let locs: [LocationDot] = [
            LocationDot(probeId: 1, name: "İstanbul", status: down ? "down" : "up", pingMs: down ? nil : 38 + id),
            LocationDot(probeId: 2, name: "Paris", status: down && id == 1 ? "down" : "up", pingMs: down && id == 1 ? nil : 96 + id),
            LocationDot(probeId: nil, name: L("demo.loc.main"), status: down ? "down" : "up", pingMs: down ? nil : Self.demoPing(id, now)),
        ]
        let info = MonitorInfo(id: m.id, name: m.name, type: m.type, active: m.active ?? true, status: m.status,
                               target: m.target, interval: 60, inMaintenance: m.inMaintenance ?? false,
                               openIncidentId: m.openIncidentId, locStates: locs, tags: m.tags ?? [])
        let since = incidentsStore.first { $0.isOpen && $0.monitorId == id }?.startedAt
        return MonitorDetail(monitor: info, uptime24h: m.uptime24h, uptime7d: down ? 99.71 : 99.91,
                             uptime30d: down ? 99.88 : 99.96, avgPing24h: Self.demoPing(id, now), openIncidentSince: since)
    }

    func seriesHourly(monitorId: Int, range: String) async throws -> HourlySeries {
        let hours = range == "30d" ? 720 : 168
        let end = now - now % 3600
        let open = incidentsStore.first { $0.isOpen && $0.monitorId == monitorId }
        var pts: [HourBucket] = []
        for k in 0..<hours {
            let t = end - (hours - 1 - k) * 3600
            var down = 0
            if [37, 38, 95].contains(k % 168) && (monitorId % 3 != 2) { down = k % 168 == 37 ? 12 : 2 }
            if let o = open, t + 3600 > o.startedAt { down = 12 }
            pts.append(HourBucket(t: t, up: 12 - min(down, 12), down: down, ping: down >= 12 ? -1 : Self.demoPing(monitorId, t)))
        }
        let pings = pts.map(\.ping).filter { $0 >= 0 }.sorted()
        let p95 = pings.isEmpty ? nil : pings[Int(Double(pings.count - 1) * 0.95)] + 40
        return HourlySeries(points: pts, p95: p95)
    }

    private func demoMonitorIncidents(_ id: Int) -> [Incident] {
        guard let m = ["bekci.app", "api.kadir.app", "durum.kadir.app", "dns.kadir.app", "mail.kadir.app", "smtp.kadir.app",
                       "panel.kadir.app", "uptime.kadir.app", "node2 ping", "cp ssh", "Postgres", "Redis", "ntfy",
                       "Yedek push"].enumerated().first(where: { $0.offset + 1 == id })?.element else { return [] }
        let day = now - now % 86400
        func make(_ k: Int, _ kind: String, start: Int, minutes: Int, cause: String) -> Incident {
            Incident(id: 5000 + id * 10 + k, kind: kind, monitorId: id, monitorName: m, serverId: nil, serverName: nil,
                     startedAt: start, resolvedAt: start + minutes * 60, cause: cause, title: nil,
                     ackedAt: start + 60, ackedBy: "kadir", ackNote: nil, snoozedUntil: 0)
        }
        return [
            make(1, "monitor", start: day - 86400 + 3 * 3600 + 600, minutes: 2, cause: "HTTP 503 Service Unavailable"),
            make(2, "degraded", start: day - 4 * 86400 + 21 * 3600 + 2400, minutes: 11, cause: L("demo.slow")),
        ]
    }

    func monitorIncidents(monitorId: Int) async throws -> [Incident] {
        let own = incidentsStore.filter { $0.monitorId == monitorId }
        return Array((own + demoMonitorIncidents(monitorId)).prefix(5))
    }

    func series24h(monitorId: Int) async throws -> [SeriesPoint] {
        var pts: [SeriesPoint] = []
        let open = incidentsStore.first { $0.isOpen && $0.monitorId == monitorId }
        var t = now - 24 * 3600
        while t <= now {
            var down = false
            if let o = open, t >= o.startedAt { down = true }
            // Geçmişte iki kısa kesinti.
            if monitorId == 1, (t > now - 9 * 3600 && t < now - 9 * 3600 + 600) { down = true }
            if monitorId == 1, (t > now - 20 * 3600 && t < now - 20 * 3600 + 900) { down = true }
            var p = Self.demoPing(monitorId, t)
            // Bir saatlik yavaşlama: ayrıntı grafiğinde p95 çizgisinin üstüne çıkan tepe.
            if (now - t) > 13 * 3600 && (now - t) < 13 * 3600 + 900 { p += 640 }
            pts.append(SeriesPoint(t: t, s: down ? 0 : 1, p: down ? -1 : p))
            // Son iki saat dakikalık: olay penceresi grafiği sık noktalı.
            t += (now - t) < 7200 ? 60 : 300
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
                   "keyword": id == 3 ? "Tüm sistemler çalışıyor" : ""]
        case "tcp":
            let parts = target.split(separator: ":")
            cfg = ["host": String(parts.first ?? ""), "port": Int(parts.last ?? "") ?? 22]
        case "ping": cfg = ["host": target, "count": 3]
        case "dns": cfg = ["host": target, "record_type": "A", "server": "1.1.1.1", "expected": ""]
        case "postgres": cfg = ["dsn": "••••", "query": "select 1"]
        case "redis": cfg = ["host": "127.0.0.1", "port": 6379]
        default: break
        }
        // panel.kadir.app ekran görüntüsü örneği: uzun ad ve uzun adres taşmamalı.
        let name = id == 7 ? L("demo.editMonitorName") : m.name
        return MonitorEditData(id: id, name: name, type: type, interval: 60, timeout: 10, retryInterval: 60, maxRetries: 2,
                               resendEvery: 0, upsideDown: false, slowMs: id == 7 ? 1500 : 0, target: target, config: cfg,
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
