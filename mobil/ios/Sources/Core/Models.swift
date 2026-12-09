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
    struct Features: Codable, Equatable {
        var twoFactor: Bool?
        var oidc: Bool?
        var oidcMobile: Bool?
        var home: Bool?
        var quickMaintenance: Bool?
        var push: Bool?
        /// GET /api/mobile/home kadran + izleyici satırları (dial, monitors[], pings).
        var homeV2: Bool?
        /// GET /api/mobile/more.
        var mobileMore: Bool?
        /// POST /api/incidents elle olay (536); yoksa Olaylar'daki + gizli.
        var manualIncident: Bool?
        /// Cihaz erişim düzeyleri (yönetimi aç/kapat, cihaz listesi). false: panelde mobil yönetim kapalı.
        var mobileManage: Bool?
        /// X-Bekci-Onay imzası (Face ID onayı).
        var confirmSig: Bool?
        /// POST /api/mobile/push type activity|activity_start (545, Canlı Etkinlik belirteçleri).
        var liveActivity: Bool?
        /// Sunucu yönetimi (540): kurallar, kanal ataması, sertifika onayı, denetim aç/kapat mobil kapsamda.
        var serverManage: Bool?
    }
    var app: String
    var version: String
    var panelId: String
    var mobileApi: Int
    var minAppApi: Int
    /// SSO başlangıç yolu (503); boşsa /api/mobile/oidc/start.
    var oidcStart: String?
    var oidcName: String?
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
    /// Cihaz erişim düzeyi (watch | respond | manage); eski panel göndermez.
    var access: String?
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
    /// Elle olay (536): durum sayfası, önem (minor | major | critical), son güncellemenin aşaması, açan.
    var pageId: Int? = nil
    var pageTitle: String? = nil
    var severity: String? = nil
    var state: String? = nil
    var createdBy: String? = nil

    var isOpen: Bool { resolvedAt == 0 }
    var isManual: Bool { kind == "manual" }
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
    /// Son 30 kontrolün yanıt süresi (ms, eskiden yeniye); başarısız kontrol nil. Eski panelde yok.
    var pings: [Int?]? = nil
    var locStates: [LocationDot]? = nil
}

struct LocationDot: Decodable, Equatable, Identifiable {
    var probeId: Int?
    var name: String
    var status: String
    var pingMs: Int?
    var id: String { name }
}

/// Kadran: dilim değerleri 0 temiz, 1 kısmi, 2 kesinti, -1 veri yok (eskiden yeniye).
struct Dial: Equatable {
    var h24: [Int]
    var d30: [Int]
    var uptime24h: Double?
    var uptime30d: Double?
    var incidents30d: Int

    /// 24 saatteki kesintili (kısmi dahil) saat sayısı.
    var badHours: Int { h24.filter { $0 > 0 }.count }
}

/// /api/mobile/home monitors[] satırı: son 24 saatin saatlik ortalama ms'si ve kesintili saatleri.
struct HomeMonitor: Equatable, Identifiable {
    var id: Int
    var name: String
    var type: String?
    var status: Int
    var active: Bool
    var inMaintenance: Bool
    var uptime24h: Double?
    var h: [Int?]
    var d: [Int]
    var lastPing: Int?

    var isPaused: Bool { !active }
    var tone: Tone {
        if isPaused { return .idle }
        if inMaintenance || status == MonitorStatus.maintenance { return .maintenance }
        switch status {
        case MonitorStatus.down: return .down
        case MonitorStatus.pending: return .degraded
        default: return .ok
        }
    }
}

/// GET /api/mobile/more (panel features.mobile_more). Rol yetmeyen alanlar gelmez.
struct MoreInfo: Decodable, Equatable {
    struct Block: Decodable, Equatable {
        var id: Int
        var title: String
        var start: Int
        var end: Int
        var ongoing: Bool
    }
    struct Maint: Decodable, Equatable {
        var active: Int
        var planned: Int
        var strip: [Block]?
    }
    struct Channel: Decodable, Equatable, Identifiable {
        var id: Int
        var name: String
        var type: String?
        var active: Bool?
        var sends14: [Int]?
        var fails14: [Int]?
    }
    struct Probe: Decodable, Equatable, Identifiable {
        var id: Int
        var name: String
        var online: Bool
        var active: Bool?
        var version: String?
        var outdated: Bool?
    }
    struct License: Decodable, Equatable {
        var active: Bool
        var plan: String?
        var daysLeft: Int?
        var expires: String?
    }
    var maint: Maint
    var tags: Int?
    var probes: [Probe]?
    var statusPages: Int?
    var channels: [Channel]?
    var users: Int?
    var auditLast: Int?
    var license: License?

    /// Kanalların günlük toplam gönderimi ve başarısız gün işareti (14 gün).
    var sendTotals: (sends: [Int], failed: [Bool]) {
        var s = Array(repeating: 0, count: 14), f = Array(repeating: false, count: 14)
        for c in channels ?? [] {
            for (i, v) in (c.sends14 ?? []).prefix(14).enumerated() { s[i] += v }
            for (i, v) in (c.fails14 ?? []).prefix(14).enumerated() where v > 0 { f[i] = true }
        }
        return (s, f)
    }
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
    var tags: [MonitorTagRef]? = nil
    var target: String? = nil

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
    /// Yeni panel (features.home_v2); eski panelde nil, ekran birinci tur görünümüne düşer.
    var dial: Dial? = nil
    var monitors: [HomeMonitor]? = nil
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
    /// Durum güncellemeleri (yeniden eskiye) ve elle olayın etkilediği izleyiciler.
    var updates: [IncidentUpdate]? = nil
    var affected: [AffectedMonitor]? = nil
}

/// Olay güncellemesi: aşama (investigating | identified | monitoring | resolved) + metin.
struct IncidentUpdate: Decodable, Equatable, Identifiable {
    var id: Int
    var time: Int
    var state: String
    var body: String
    var username: String? = nil

    static let states = ["investigating", "identified", "monitoring", "resolved"]
}

struct AffectedMonitor: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
}

/// GET /api/status-pages satırı (yalnız gereken alanlar).
struct StatusPageBrief: Decodable, Equatable, Identifiable {
    var id: Int
    var title: String
    var slug: String?
}

/// POST/PUT /api/incidents gövdesi (elle olay). PUT yalnız başlık, önem ve izleyicileri değiştirir.
struct ManualIncidentBody: Encodable, Equatable {
    var pageId: Int
    var title: String
    var severity: String
    var monitorIds: [Int]
    var state: String = "investigating"
    var body: String = ""

    enum CodingKeys: String, CodingKey {
        case title, severity, state, body
        case pageId = "page_id"
        case monitorIds = "monitor_ids"
    }

    /// Panel önemi; uygulamada etki olarak gösterilir: kesinti, kısmi kesinti, bilgi.
    static let severities = ["critical", "major", "minor"]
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
    var oldestSecurity: Int? = nil
    var fwActive: Int?
    var avOk: Int?
    /// Defender imza yaşı (saat; -1 bilinmiyor).
    var avSigAgeH: Int? = nil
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
    /// Son bir saatin dakikalık CPU değerleri (eskiden yeniye; eski panelde yok).
    var cpuHist: [Double]? = nil
    var diskForecast: [DiskForecast]? = nil

    /// En yakın dolma tahmini (büyüyen bölümler arasında).
    var nearestForecast: DiskForecast? {
        diskForecast?.filter(\.isGrowing).min { ($0.days ?? 0) < ($1.days ?? 0) }
    }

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
    /// 428 confirm_required nedeni.
    var reason: String?
}

/// GET /api/mobile/devices satırı (panel mobileDeviceView).
struct MobileDeviceItem: Decodable, Identifiable, Equatable {
    var id: Int
    var name: String
    var platform: String?
    var appVersion: String?
    var username: String?
    var manage: Bool?
    var confirmKeyAt: Int?
    var createdAt: Int?
    var lastUsedAt: Int?
    var revokedAt: Int?
    var current: Bool?
    /// Etkin düzey: watch | respond | manage.
    var access: String?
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
                  pings: c.opt("pings"), inMaintenance: c.opt("inMaintenance"), openIncidentId: c.opt("openIncidentId"),
                  tags: c.opt("tags"), target: c.opt("target"))
    }
}

extension Dial: Decodable {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        self.init(h24: c.opt("h24", "h24") ?? [], d30: c.opt("d30") ?? [],
                  uptime24h: c.opt("uptime24h", "uptime24H"), uptime30d: c.opt("uptime30d", "uptime30D"),
                  incidents30d: c.opt("incidents30d", "incidents30D") ?? 0)
    }
}

extension HomeMonitor: Decodable {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        self.init(id: try c.req("id"), name: try c.req("name"), type: c.opt("type"),
                  status: c.opt("status") ?? MonitorStatus.pending, active: c.opt("active") ?? true,
                  inMaintenance: c.opt("inMaintenance") ?? false, uptime24h: c.opt("uptime24h", "uptime24H"),
                  h: c.opt("h") ?? [], d: c.opt("d") ?? [], lastPing: c.opt("lastPing"))
    }
}

// MARK: İzleyici ayrıntısı (GET /api/monitors/{id}, /series, /incidents)

struct MonitorTagRef: Decodable, Equatable, Hashable {
    var id: Int
    var name: String
    var value: String?
}

/// GET /api/monitors/{id} "monitor" nesnesi; yalnız ayrıntı ekranının kullandığı alanlar.
struct MonitorInfo: Equatable {
    var id: Int
    var name: String
    var type: String?
    var active: Bool
    var status: Int
    var target: String?
    var interval: Int?
    var inMaintenance: Bool
    var openIncidentId: Int?
    var locStates: [LocationDot]
    var tags: [MonitorTagRef]

    var isPaused: Bool { !active }
    var tone: Tone {
        if !active || inMaintenance || status == MonitorStatus.maintenance { return .maintenance }
        switch status {
        case MonitorStatus.down: return .down
        case MonitorStatus.pending: return .degraded
        default: return .ok
        }
    }
}

struct MonitorDetail: Equatable {
    var monitor: MonitorInfo
    var uptime24h: Double?
    var uptime7d: Double?
    var uptime30d: Double?
    var avgPing24h: Int?
    var openIncidentSince: Int?
}

/// /series?range=7d|30d: saatlik kovalar ve dönemin p95 yanıt süresi.
struct HourBucket: Decodable, Equatable {
    var t: Int
    var up: Int
    var down: Int
    var ping: Int
}

struct HourlySeries: Decodable, Equatable {
    var points: [HourBucket]
    var p95: Int?
}

extension MonitorInfo: Decodable {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        self.init(id: try c.req("id"), name: try c.req("name"), type: c.opt("type"), active: c.opt("active") ?? true,
                  status: c.opt("status") ?? MonitorStatus.pending, target: c.opt("target"), interval: c.opt("interval"),
                  inMaintenance: c.opt("inMaintenance") ?? false, openIncidentId: c.opt("openIncidentId"),
                  locStates: c.opt("locStates") ?? [], tags: c.opt("tags") ?? [])
    }
}

extension MonitorDetail: Decodable {
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: AnyKey.self)
        // "uptime" sözlüğünün anahtarları "24h", "7d", "30d"; değer null olabilir.
        let up: [String: Double?] = c.opt("uptime") ?? [:]
        self.init(monitor: try c.req("monitor"), uptime24h: up["24h"] ?? nil, uptime7d: up["7d"] ?? nil,
                  uptime30d: up["30d"] ?? nil, avgPing24h: c.opt("avgPing24h", "avgPing24H"),
                  openIncidentSince: c.opt("openIncidentSince"))
    }
}
