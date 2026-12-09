import Foundation

/// Bakım penceresi (GET /api/maintenance; panel store/maintenance.go Maintenance + status, next_start, next_end).
/// Tarih/saat alanları pencerenin kendi saat dilimindedir (timezone; panel varsayılanı Europe/Istanbul).
struct Maintenance: Decodable, Equatable, Identifiable {
    var id: Int
    var title: String
    var description: String?
    var active: Bool
    var strategy: String
    var timezone: String?
    var start: String?
    var end: String?
    var weekdays: [Int]?
    var startTime: String?
    var endTime: String?
    var dateFrom: String?
    var dateTo: String?
    var cron: String?
    var durationMinutes: Int?
    var allMonitors: Bool?
    var monitorIds: [Int]?
    var allServers: Bool?
    var serverIds: [Int]?
    /// active | scheduled | ended | inactive
    var status: String?
    var nextStart: Int?
    var nextEnd: Int?

    enum Strategy {
        static let manual = "manual", once = "once", weekly = "recurring_weekly", daily = "recurring_daily", cron = "cron"
    }

    var tz: TimeZone { MaintTime.zone(timezone) }
    var isOngoing: Bool { status == "active" }
    var isEnded: Bool { status == "ended" }
    /// Uygulamada düzenlenebilen zamanlama: tek seferlik ve haftalık. Diğerleri yalnız gösterilir.
    var scheduleEditable: Bool { strategy == Strategy.once || strategy == Strategy.weekly }
}

/// POST/PUT /api/maintenance gövdesi (panel maintenanceInput).
struct MaintenanceInput: Encodable, Equatable {
    var title: String
    var description: String = ""
    var active: Bool = true
    var strategy: String
    var timezone: String
    var start: String = ""
    var end: String = ""
    var weekdays: [Int] = []
    var startTime: String = ""
    var endTime: String = ""
    var dateFrom: String = ""
    var dateTo: String = ""
    var cron: String = ""
    var durationMinutes: Int = 0
    var allMonitors: Bool = false
    var monitorIds: [Int] = []
    var allServers: Bool = false
    var serverIds: [Int] = []

    enum CodingKeys: String, CodingKey {
        case title, description, active, strategy, timezone, start, end, weekdays, cron
        case startTime = "start_time", endTime = "end_time", dateFrom = "date_from", dateTo = "date_to"
        case durationMinutes = "duration_minutes", allMonitors = "all_monitors", monitorIds = "monitor_ids"
        case allServers = "all_servers", serverIds = "server_ids"
    }

    /// Düzenlemede yalnız gösterilen stratejinin alanları olduğu gibi korunur.
    init(title: String, strategy: String, timezone: String) {
        self.title = title; self.strategy = strategy; self.timezone = timezone
    }

    init(from m: Maintenance) {
        title = m.title; description = m.description ?? ""; active = m.active; strategy = m.strategy
        timezone = m.timezone ?? MaintTime.defaultZone
        start = m.start ?? ""; end = m.end ?? ""; weekdays = m.weekdays ?? []
        startTime = m.startTime ?? ""; endTime = m.endTime ?? ""; dateFrom = m.dateFrom ?? ""; dateTo = m.dateTo ?? ""
        cron = m.cron ?? ""; durationMinutes = m.durationMinutes ?? 0
        allMonitors = m.allMonitors ?? false; monitorIds = m.monitorIds ?? []
        allServers = m.allServers ?? false; serverIds = m.serverIds ?? []
    }
}

struct StatusPageItem: Decodable, Equatable, Identifiable {
    var id: Int
    var title: String
}

/// Bakım yönetimi uçları. Okuma ve duraklat/sürdür/bitir müdahale düzeyinde; ekle, düzenle, sil ve duyuru
/// yönetim düzeyinde (features.mobile_manage). Sil imzalıdır (X-Bekci-Onay).
protocol MaintenanceAPI {
    func maintenances() async throws -> [Maintenance]
    func createMaintenance(_ m: MaintenanceInput) async throws -> Maintenance
    func updateMaintenance(id: Int, _ m: MaintenanceInput) async throws -> Maintenance
    func deleteMaintenance(id: Int, signer: ConfirmSigner?) async throws
    func pauseMaintenance(id: Int) async throws
    func resumeMaintenance(id: Int) async throws
    func endMaintenance(id: Int) async throws
    func statusPages() async throws -> [StatusPageItem]
    /// POST /api/status-pages/{id}/announcements (önem info).
    func announce(pageId: Int, title: String, body: String, startsAt: Int, endsAt: Int) async throws
}

extension BekciClient: MaintenanceAPI {
    func maintenances() async throws -> [Maintenance] { try await get("/api/maintenance") }

    private func decodeMaintenance(_ data: Data) throws -> Maintenance {
        do { return try Wire.decoder.decode(Maintenance.self, from: data) } catch { throw BekciError.decoding }
    }

    func createMaintenance(_ m: MaintenanceInput) async throws -> Maintenance {
        try decodeMaintenance(try await request("POST", "/api/maintenance", body: m))
    }

    func updateMaintenance(id: Int, _ m: MaintenanceInput) async throws -> Maintenance {
        try decodeMaintenance(try await request("PUT", "/api/maintenance/\(id)", body: m))
    }

    func deleteMaintenance(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/maintenance/\(id)", signer: signer)
    }

    func pauseMaintenance(id: Int) async throws {
        _ = try await request("POST", "/api/maintenance/\(id)/pause", body: EmptyBody())
    }

    func resumeMaintenance(id: Int) async throws {
        _ = try await request("POST", "/api/maintenance/\(id)/resume", body: EmptyBody())
    }

    func statusPages() async throws -> [StatusPageItem] { try await get("/api/status-pages") }

    func announce(pageId: Int, title: String, body: String, startsAt: Int, endsAt: Int) async throws {
        struct Body: Encodable {
            var title: String, body: String, severity = "info", startsAt: Int, endsAt: Int
            enum CodingKeys: String, CodingKey { case title, body, severity, startsAt = "starts_at", endsAt = "ends_at" }
        }
        _ = try await request("POST", "/api/status-pages/\(pageId)/announcements",
                              body: Body(title: title, body: body, startsAt: startsAt, endsAt: endsAt))
    }
}

// MARK: Örnek panel

extension DemoAPI: MaintenanceAPI {
    /// Taslaktaki örnek: 1 süren, 2 planlı (biri haftalık), 1 biten; Daha fazla şeridiyle aynı bloklar.
    static func demoMaintenances(now n: Int) -> [Maintenance] {
        let tz = MaintTime.zone(nil)
        func local(_ t: Int) -> String { MaintTime.localString(t, tz: tz) }
        func hm(_ t: Int) -> String { MaintTime.hmString(t, tz: tz) }
        var a = Maintenance(id: 1, title: "Postgres yükseltme", description: "", active: true, strategy: Maintenance.Strategy.once,
                            timezone: MaintTime.defaultZone, start: local(n - 40 * 60), end: local(n + 20 * 60),
                            allMonitors: false, monitorIds: [1, 2], allServers: false, serverIds: [3],
                            status: "active", nextStart: n - 40 * 60, nextEnd: n + 20 * 60)
        a.weekdays = []
        var b = a
        // Taslak "Bakım planla" şeridi: 03:00 Coolify yedeği (30 dk), 08:00 haftalık güncelleme (1 sa).
        let s2 = n + 12 * 3600 + 25 * 60
        b.id = 2; b.title = "Coolify yedeği"; b.start = local(s2); b.end = local(s2 + 1800)
        b.monitorIds = [3]; b.serverIds = [2]; b.status = "scheduled"; b.nextStart = s2; b.nextEnd = s2 + 1800
        var c = a
        c.id = 3; c.title = "haftalık güncelleme"; c.strategy = Maintenance.Strategy.weekly; c.start = ""; c.end = ""
        let s3 = n + 17 * 3600 + 25 * 60, e3 = s3 + 3600
        let wd = Calendar(identifier: .gregorian).dateComponents(in: tz, from: Date(timeIntervalSince1970: TimeInterval(s3))).weekday ?? 1
        c.weekdays = [wd - 1]; c.startTime = hm(s3); c.endTime = hm(e3)
        c.monitorIds = [5]; c.serverIds = []; c.allMonitors = false; c.status = "scheduled"; c.nextStart = s3; c.nextEnd = e3
        var d = a
        d.id = 4; d.title = "Yedekleme deposu taşıma"; d.start = local(n - 3 * 86400); d.end = local(n - 3 * 86400 + 5400)
        d.monitorIds = []; d.allMonitors = true; d.serverIds = []; d.status = "ended"; d.nextStart = 0; d.nextEnd = 0
        return [a, b, c, d]
    }

    func maintenances() async throws -> [Maintenance] {
        if demoMaint == nil { demoMaint = Self.demoMaintenances(now: demoNow) }
        return demoMaint ?? []
    }

    private func demoView(_ id: Int, _ m: MaintenanceInput) -> Maintenance {
        let tz = MaintTime.zone(m.timezone)
        var s = MaintTime.parseLocal(m.start, tz: tz) ?? Int(Date().timeIntervalSince1970)
        var e = MaintTime.parseLocal(m.end, tz: tz) ?? s + 3600
        if m.strategy == Maintenance.Strategy.weekly, let d = MaintTime.parseDay(m.dateFrom, tz: tz) {
            s = d + MaintTime.minutes(m.startTime) * 60
            e = d + MaintTime.minutes(m.endTime) * 60
            if e <= s { e += 86400 }
        }
        let n = Int(Date().timeIntervalSince1970)
        return Maintenance(id: id, title: m.title, description: m.description, active: m.active, strategy: m.strategy,
                           timezone: m.timezone, start: m.start, end: m.end, weekdays: m.weekdays, startTime: m.startTime,
                           endTime: m.endTime, dateFrom: m.dateFrom, dateTo: m.dateTo, cron: m.cron,
                           durationMinutes: m.durationMinutes, allMonitors: m.allMonitors, monitorIds: m.monitorIds,
                           allServers: m.allServers, serverIds: m.serverIds,
                           status: !m.active ? "inactive" : (s <= n && n < e ? "active" : (e <= n ? "ended" : "scheduled")),
                           nextStart: s, nextEnd: e)
    }

    func createMaintenance(_ m: MaintenanceInput) async throws -> Maintenance {
        _ = try await maintenances()
        let id = (demoMaint?.map(\.id).max() ?? 0) + 1
        let v = demoView(id, m)
        demoMaint?.append(v)
        return v
    }

    func updateMaintenance(id: Int, _ m: MaintenanceInput) async throws -> Maintenance {
        let v = demoView(id, m)
        if let i = demoMaint?.firstIndex(where: { $0.id == id }) { demoMaint?[i] = v }
        return v
    }

    func deleteMaintenance(id: Int, signer: ConfirmSigner?) async throws { demoMaint?.removeAll { $0.id == id } }

    func pauseMaintenance(id: Int) async throws {
        if let i = demoMaint?.firstIndex(where: { $0.id == id }) { demoMaint?[i].active = false; demoMaint?[i].status = "inactive" }
    }

    func resumeMaintenance(id: Int) async throws {
        if let i = demoMaint?.firstIndex(where: { $0.id == id }), let m = demoMaint?[i] {
            demoMaint?[i] = demoView(id, { var x = MaintenanceInput(from: m); x.active = true; return x }())
        }
    }

    func statusPages() async throws -> [StatusPageItem] {
        [StatusPageItem(id: 1, title: "Serversystem müşteri durumu"), StatusPageItem(id: 2, title: "Bekci durum")]
    }

    func announce(pageId: Int, title: String, body: String, startsAt: Int, endsAt: Int) async throws {}
}

// MARK: Zaman

/// Bakım zamanları panelin saat dilimiyle gösterilir ve girilir (web arayüzüyle aynı: Europe/Istanbul).
enum MaintTime {
    static let defaultZone = "Europe/Istanbul"

    /// Örnek panel: taslağın saatleri cihazın yerel saatiyle (14:35) çizilir.
    static var demoLocal = false

    static func zone(_ id: String?) -> TimeZone {
        if demoLocal { return .current }
        return TimeZone(identifier: (id?.isEmpty == false ? id : nil) ?? defaultZone) ?? .current
    }

    private static func formatter(_ fmt: String, tz: TimeZone) -> DateFormatter {
        let f = DateFormatter()
        f.locale = Locale(identifier: "en_US_POSIX")
        f.calendar = Calendar(identifier: .gregorian)
        f.timeZone = tz
        f.dateFormat = fmt
        return f
    }

    static func localString(_ unix: Int, tz: TimeZone) -> String {
        formatter("yyyy-MM-dd'T'HH:mm", tz: tz).string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    }

    static func dayString(_ unix: Int, tz: TimeZone) -> String {
        formatter("yyyy-MM-dd", tz: tz).string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    }

    static func hmString(_ unix: Int, tz: TimeZone) -> String {
        formatter("HH:mm", tz: tz).string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    }

    static func parseLocal(_ s: String?, tz: TimeZone) -> Int? {
        guard let s, !s.isEmpty, let d = formatter("yyyy-MM-dd'T'HH:mm", tz: tz).date(from: s) else { return nil }
        return Int(d.timeIntervalSince1970)
    }

    static func parseDay(_ s: String?, tz: TimeZone) -> Int? {
        guard let s, !s.isEmpty, let d = formatter("yyyy-MM-dd", tz: tz).date(from: s) else { return nil }
        return Int(d.timeIntervalSince1970)
    }

    /// "15:04" -> dakika.
    static func minutes(_ hm: String?) -> Int {
        let p = (hm ?? "").split(separator: ":").compactMap { Int($0) }
        return p.count == 2 ? p[0] * 60 + p[1] : 0
    }

    /// Kullanıcı diliyle saat (panelin saat diliminde).
    static func time(_ unix: Int, tz: TimeZone) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        f.timeZone = tz
        f.setLocalizedDateFormatFromTemplate("HHmm")
        return f.string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    }

    /// "4 Ara Per 23:00" (bugünse yalnız saat).
    static func dayTime(_ unix: Int, tz: TimeZone, now: Int) -> String {
        var cal = Calendar(identifier: .gregorian)
        cal.timeZone = tz
        let d = Date(timeIntervalSince1970: TimeInterval(unix))
        if cal.isDate(d, inSameDayAs: Date(timeIntervalSince1970: TimeInterval(now))) {
            // Taslak: akşam saatleri "Bu gece 23:00".
            return cal.component(.hour, from: d) >= 18 ? L("maint.tonight", time(unix, tz: tz)) : time(unix, tz: tz)
        }
        let f = DateFormatter()
        f.locale = Locale.current
        f.timeZone = tz
        f.setLocalizedDateFormatFromTemplate("dMMMEEEHHmm")
        return f.string(from: d)
    }

    /// Haftanın günleri, panel sırasıyla (0 = Pazar), kullanıcı dilinde kısa ad.
    static func weekdayName(_ go: Int) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        let names = f.shortWeekdaySymbols ?? []
        return go >= 0 && go < names.count ? names[go] : "\(go)"
    }

    /// Pazartesi başlı görüntü sırası.
    static let weekOrder = [1, 2, 3, 4, 5, 6, 0]
}
