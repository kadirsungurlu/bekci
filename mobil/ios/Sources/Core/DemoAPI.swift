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
        incidentsStore = inc

        func srv(_ id: Int, _ name: String, state: String = "online", seen: Int = 20, cpu: Double, mem: Double, disk: Double, firing: [String] = []) -> ServerItem {
            ServerItem(id: id, name: name, active: true, state: state, lastSeenAt: n - seen, firing: firing,
                       firingDetail: firing.contains("disk") ? [FiringAlert(metric: "disk", mount: "/", value: disk, threshold: 90, unit: "%", level: "critical")] : nil,
                       latest: ServerStats(cpu: cpu, load1: cpu / 40, memTotal: 8_000_000_000, memUsed: 8_000_000_000 * mem / 100,
                                           swapTotal: 0, swapUsed: 0, uptime: 86400 * 41,
                                           disks: [DiskInfo(mount: "/", total: 100_000_000_000, used: 100_000_000_000 * disk / 100)]),
                       host: ServerHost(hostname: name.lowercased().replacingOccurrences(of: " ", with: "-"), platform: "ubuntu 24.04", kernel: "6.8.0", cores: 4, threads: 8),
                       security: ServerSecurity(updTotal: 6, updSecurity: 2, rebootRequired: false, fwActive: 1, avOk: -1),
                       inMaintenance: false, containerCount: 7, tempMax: nil)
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
            ProblemMonitor(id: $0.monitorId ?? 0, name: $0.monitorName ?? "", type: "http", status: 0, openIncidentId: $0.id)
        }
        let badServers = serversStore.filter { !$0.firingList.isEmpty || $0.isOffline }.map {
            ProblemServer(id: $0.id, name: $0.name, state: $0.state, firing: $0.firingList, firingDetail: $0.firingDetail, lastSeenAt: $0.lastSeenAt)
        }
        let total = 14
        let summary = Summary(down: problems.count, up: total - 1 - problems.count, total: total, paused: 1, pending: 0,
                              maintenance: maintenanceStore.count, incidents24h: 3, uptime24h: 99.4)
        return Home(time: now, summary: summary, openIncidents: open, problemMonitors: problems, problemMonitorsMore: false,
                    problemServers: badServers, maintenance: maintenanceStore)
    }

    func incidents(limit: Int) async throws -> [Incident] { Array(incidentsStore.prefix(limit)) }

    func incidentDetail(id: Int) async throws -> IncidentDetail {
        guard let inc = incidentsStore.first(where: { $0.id == id }) else { throw BekciError.server("404") }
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

    func servers() async throws -> [ServerItem] { serversStore }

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
            return MonitorItem(id: id, name: name, type: "http", active: id != 13, status: isDown ? 0 : 1,
                               uptime24h: isDown ? 97.8 : 100 - Double(i % 3) * 0.05, pings: [120 + i * 9],
                               inMaintenance: false, openIncidentId: inc?.id)
        }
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
            pts.append(SeriesPoint(t: t, s: down ? 0 : 1, p: down ? -1 : 120))
            t += 300
        }
        return pts
    }

    func quickMaintenance(minutes: Int, title: String) async throws {
        nextMaintenanceId += 1
        maintenanceStore.append(MaintenanceItem(id: nextMaintenanceId, title: title, status: "active",
                                                nextEnd: now + minutes * 60, allMonitors: true))
    }

    func endMaintenance(id: Int) async throws { maintenanceStore.removeAll { $0.id == id } }
    func registerPush(token: String, env: String, locale: String) async throws {}
    func revokeDevice(id: Int) async throws {}
}
