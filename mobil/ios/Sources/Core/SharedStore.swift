import Foundation

/// Uygulama ile widget arasında App Group (group.app.kadir.bekci) üzerinden paylaşılan bilgi:
/// hangi panele bağlı olunduğu ve son ana ekran özeti. Belirteç burada değil, Keychain ortak grubundadır.
enum SharedStore {
    static let appGroup = "group.app.kadir.bekci"
    private static let accountKey = "widget.account"
    private static let snapshotKey = "widget.snapshot"

    struct Account: Codable, Equatable {
        var address: String
        var demo: Bool
    }

    static var defaults: UserDefaults { UserDefaults(suiteName: appGroup) ?? .standard }

    static var account: Account? {
        get { defaults.data(forKey: accountKey).flatMap { try? JSONDecoder().decode(Account.self, from: $0) } }
        set {
            if let newValue, let data = try? JSONEncoder().encode(newValue) {
                defaults.set(data, forKey: accountKey)
            } else {
                defaults.removeObject(forKey: accountKey)
                defaults.removeObject(forKey: snapshotKey)
            }
        }
    }

    static var snapshot: WidgetSnapshot? {
        get { defaults.data(forKey: snapshotKey).flatMap { try? JSONDecoder().decode(WidgetSnapshot.self, from: $0) } }
        set {
            if let newValue, let data = try? JSONEncoder().encode(newValue) {
                defaults.set(data, forKey: snapshotKey)
            } else {
                defaults.removeObject(forKey: snapshotKey)
            }
        }
    }
}

/// Widget'ın çizdiği her şey; /api/mobile/home yanıtından türetilir (MOBIL-TASARIM-2 8: dial, problem_monitors).
struct WidgetSnapshot: Codable, Equatable {
    struct Problem: Codable, Equatable, Identifiable {
        var id: Int
        var name: String
        var incidentId: Int?
        var startedAt: Int?
        /// Son 30 kontrolün yanıt süresi (ms); başarısız kontrol nil.
        var pings: [Int?]

        var link: URL {
            if let i = incidentId { return URL(string: "bekci://olay/\(i)")! }
            return URL(string: "bekci://izleyici/\(id)")!
        }
    }

    var time: Int
    var d30: [Int]
    var h24: [Int]
    var uptime24h: Double?
    var incidents30d: Int
    var badHours: Int
    var downCount: Int
    var problems: [Problem]

    var nowDown: Bool { downCount > 0 }

    init(home: Home) {
        time = home.time
        let dial = home.dial
        d30 = dial?.d30 ?? Array(repeating: -1, count: 30)
        h24 = dial?.h24 ?? Array(repeating: -1, count: 24)
        uptime24h = dial?.uptime24h ?? home.summary.uptime24h
        incidents30d = dial?.incidents30d ?? 0
        badHours = dial?.badHours ?? 0
        let listed = home.problemMonitors.count
        downCount = listed + (home.problemMonitorsMore == true ? max(0, home.summary.down - listed) : 0)
        let opened = Dictionary(home.openIncidents.map { ($0.id, $0.startedAt) }, uniquingKeysWith: { a, _ in a })
        problems = home.problemMonitors.map { m in
            Problem(id: m.id, name: m.name, incidentId: m.openIncidentId,
                    startedAt: m.openIncidentId.flatMap { opened[$0] }, pings: m.pings ?? [])
        }
        // En uzun süren kesinti önce.
        problems.sort { ($0.startedAt ?? Int.max) < ($1.startedAt ?? Int.max) }
    }

    /// En uzun açık kesintinin süresi (sn).
    func longest(now: Int) -> Int? {
        problems.compactMap(\.startedAt).min().map { max(0, now - $0) }
    }

    func duration(of p: Problem, now: Int) -> Int? { p.startedAt.map { max(0, now - $0) } }
}
