import Foundation

// Panel yanıtları (internal/apidocs/openapi.yaml, /api/mobile/* ve ilgili okuma uçları).
// Çözücü convertFromSnakeCase kullanır. Yeni alanlar yok sayılır; boş olabilen alanlar isteğe bağlıdır.

enum MonitorStatus {
    static let down = 0
    static let up = 1
    static let pending = 2
    static let maintenance = 3
}

struct PanelInfo: Decodable, Equatable {
    struct Features: Decodable, Equatable {
        var twoFactor: Bool?
        var oidc: Bool?
        var oidcMobile: Bool?
        var home: Bool?
        var quickMaintenance: Bool?
        var push: Bool?
    }
    var app: String
    var version: String
    var panelId: String
    var mobileApi: Int
    var minAppApi: Int
    var features: Features?
}

struct DeviceInfo: Decodable, Equatable {
    var id: Int
    var name: String
    var platform: String?
    var current: Bool?
}

struct UserInfo: Decodable, Equatable {
    var id: Int
    var username: String
    var displayName: String?
    var role: String?
}

struct LoginResult: Decodable {
    var token: String
    var device: DeviceInfo
    var user: UserInfo
    var role: String
    var readOnly: Bool
    var version: String
}

struct TwoFactorChallenge: Decodable {
    var twoFactorRequired: Bool
    var challenge: String
}

struct Summary: Decodable, Equatable {
    var down: Int
    var up: Int
    var total: Int
    var paused: Int
    var pending: Int
    var maintenance: Int
    var incidents24h: Int?
    var uptime24h: Double?
}

struct Incident: Decodable, Equatable, Identifiable {
    var id: Int
    var kind: String
    var monitorId: Int?
    var monitorName: String?
    var serverId: Int?
    var serverName: String?
    var startedAt: Int
    var resolvedAt: Int
    var cause: String?
    var title: String?
    var ackedAt: Int?
    var ackedBy: String?
    var ackNote: String?
    var snoozedUntil: Int?

    var isOpen: Bool { resolvedAt == 0 }
    var isAcked: Bool { (ackedAt ?? 0) > 0 }

    func isSnoozed(now: Int) -> Bool { (snoozedUntil ?? 0) > now }

    /// Satırda görünen ad: monitör, sunucu ya da elle açılan olayın başlığı.
    var displayName: String {
        for candidate in [monitorName, serverName, title] {
            if let c = candidate, !c.isEmpty { return c }
        }
        return "#\(id)"
    }

    func duration(now: Int) -> Int { max(0, (isOpen ? now : resolvedAt) - startedAt) }
}

struct ProblemMonitor: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var type: String?
    var status: Int
    var openIncidentId: Int?
}

/// GET /api/monitors satırı (yalnız mobilde kullanılan alanlar).
struct MonitorItem: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var type: String?
    var active: Bool?
    var status: Int
    var uptime24h: Double?
    var pings: [Int]?
    var inMaintenance: Bool?
    var openIncidentId: Int?

    var isPaused: Bool { active == false }
    var lastPing: Int? { pings?.last(where: { $0 >= 0 }) }
}

struct ProblemServer: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var state: String
    var firing: [String]?
    var firingDetail: [FiringAlert]?
    var lastSeenAt: Int?
}

struct MaintenanceItem: Decodable, Equatable, Identifiable {
    var id: Int
    var title: String
    var status: String?
    var nextEnd: Int?
    var allMonitors: Bool?
}

struct Home: Decodable, Equatable {
    var time: Int
    var summary: Summary
    var openIncidents: [Incident]
    var problemMonitors: [ProblemMonitor]
    var problemMonitorsMore: Bool?
    var problemServers: [ProblemServer]
    var maintenance: [MaintenanceItem]
}

struct IncidentLocation: Decodable, Equatable, Identifiable {
    var probeId: Int?
    var name: String
    var status: String
    var message: String?
    var id: String { name }
}

struct IncidentEvent: Decodable, Equatable, Identifiable {
    var id: Int
    var time: Int
    var kind: String
    var location: String?
    var message: String?
}

struct MonitorBrief: Decodable, Equatable {
    var id: Int
    var name: String
    var type: String?
    var target: String?
    var status: Int?
    var inMaintenance: Bool?
}

struct IncidentDetail: Decodable, Equatable {
    var incident: Incident
    var monitor: MonitorBrief?
    var locations: [IncidentLocation]?
    var events: [IncidentEvent]?
}

struct SeriesPoint: Decodable, Equatable {
    var t: Int
    var s: Int
    var p: Int?
}

struct SeriesResponse: Decodable {
    var points: [SeriesPoint]
}

struct DiskInfo: Decodable, Equatable, Identifiable {
    var mount: String
    var total: Double
    var used: Double
    var id: String { mount }
    var pct: Double { total > 0 ? used / total * 100 : 0 }
}

struct ServerStats: Decodable, Equatable {
    var cpu: Double?
    var load1: Double?
    var memTotal: Double?
    var memUsed: Double?
    var swapTotal: Double?
    var swapUsed: Double?
    var uptime: Int?
    var disks: [DiskInfo]?

    var memPct: Double? {
        guard let t = memTotal, t > 0, let u = memUsed else { return nil }
        return u / t * 100
    }
    var diskPct: Double? { disks?.map(\.pct).max() }
}

struct ServerHost: Decodable, Equatable {
    var hostname: String?
    var platform: String?
    var kernel: String?
    var cores: Int?
    var threads: Int?
}

struct ServerSecurity: Decodable, Equatable {
    var updTotal: Int?
    var updSecurity: Int?
    var rebootRequired: Bool?
    var fwActive: Int?
    var avOk: Int?
}

/// Tetiklenen uyarının ölçülen değeri ve eşiği (panel `firing_detail`, `firing` ile aynı sırada).
struct FiringAlert: Decodable, Equatable {
    var metric: String
    var mount: String?
    var value: Double?
    var threshold: Double?
    var unit: String?
    var level: String?

    /// "Disk %91, eşik %90". Eşik yoksa yalnız değer, değer de yoksa yalnız ad.
    static func text(names: [String], details: [FiringAlert]?, latest: ServerStats?) -> String {
        names.enumerated().map { i, name in
            var label = NSLocalizedString("metric." + name, comment: "") == "metric." + name ? name : L("metric." + name)
            let d = details?.first { $0.metric == name } ?? ((details?.count == names.count) ? details?[i] : nil)
            if let m = d?.mount, !m.isEmpty, m != "/" { label += " " + m }
            var value = d?.value
            if value == nil {
                switch name {
                case "cpu": value = latest?.cpu
                case "memory": value = latest?.memPct
                case "disk": value = latest?.diskPct
                default: break
                }
            }
            guard let v = value else { return label }
            let unit = d?.unit ?? "%"
            func num(_ x: Double) -> String { String(Int(x.rounded())) }
            if unit == "%" {
                if let t = d?.threshold { return L("alert.valueThreshold", label, num(v), num(t)) }
                return L("alert.value", label, num(v))
            }
            func u(_ x: Double) -> String { unit == "d" ? L(Int(x.rounded()) == 1 ? "unit.day" : "unit.days") : unit }
            if let t = d?.threshold { return L("alert.valueThresholdUnit", label, num(v), u(v), num(t), u(t)) }
            return L("alert.valueUnit", label, num(v), u(v))
        }.joined(separator: ", ")
    }
}

struct ServerItem: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var active: Bool?
    var state: String
    var lastSeenAt: Int?
    var firing: [String]?
    var firingDetail: [FiringAlert]?
    var latest: ServerStats?
    var host: ServerHost?
    var security: ServerSecurity?
    var inMaintenance: Bool?
    var containerCount: Int?
    var tempMax: Double?

    var firingList: [String] { firing ?? [] }

    var firingText: String { FiringAlert.text(names: firingList, details: firingDetail, latest: latest) }
    /// Çevrimdışı sunucu kesinti, uyarısı olan sunucu uyarı sayılır.
    var isOffline: Bool { state == "offline" || state == "unavailable" }
    var hasWarning: Bool { !firingList.isEmpty }
    /// Ajan hiç örnek göndermedi (kurulum/doğrulama bekleniyor).
    var isWaiting: Bool { state == "waiting" }
    /// Sunucu ya da metrik toplama panelde kapalı.
    var isDisabled: Bool { state == "disabled" }

    var tone: Tone {
        if isOffline { return .down }
        if isWaiting || isDisabled { return .idle }
        if hasWarning { return .degraded }
        if inMaintenance == true { return .maintenance }
        return .ok
    }

    var stateText: String {
        if isOffline { return L("server.offline") }
        if isWaiting { return L("server.waiting") }
        if isDisabled { return L("server.disabled") }
        if hasWarning { return L("status.degraded") }
        return L("server.online")
    }
}

struct ServersResponse: Decodable {
    var servers: [ServerItem]
}

struct APIErrorBody: Decodable {
    var error: String?
    var code: String?
}

// "uptime_24h", "incidents_24h": convertFromSnakeCase rakamla başlayan parçayı
// platforma göre "24h" ya da "24H" yapabilir; ikisi de denenir.
private struct AnyKey: CodingKey {
    var stringValue: String
    var intValue: Int? { nil }
    init(_ s: String) { stringValue = s }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

private extension KeyedDecodingContainer where K == AnyKey {
    func opt<T: Decodable>(_ names: String...) -> T? {
        for n in names { if let v = try? decodeIfPresent(T.self, forKey: AnyKey(n)) { return v } }
        return nil
    }
    func req<T: Decodable>(_ name: String) throws -> T { try decode(T.self, forKey: AnyKey(name)) }
}

extension Summary {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        self.init(down: try c.req("down"), up: try c.req("up"), total: try c.req("total"),
                  paused: c.opt("paused") ?? 0, pending: c.opt("pending") ?? 0, maintenance: c.opt("maintenance") ?? 0,
                  incidents24h: c.opt("incidents24h", "incidents24H"), uptime24h: c.opt("uptime24h", "uptime24H"))
    }
}

extension MonitorItem {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        self.init(id: try c.req("id"), name: try c.req("name"), type: c.opt("type"), active: c.opt("active"),
                  status: c.opt("status") ?? MonitorStatus.pending, uptime24h: c.opt("uptime24h", "uptime24H"),
                  pings: c.opt("pings"), inMaintenance: c.opt("inMaintenance"), openIncidentId: c.opt("openIncidentId"))
    }
}
