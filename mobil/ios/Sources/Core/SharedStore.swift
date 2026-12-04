import Foundation

/// Uygulama ile widget arasında paylaşılan bilgi: hangi panele bağlı olunduğu ve son ana ekran özeti.
/// Keychain ortak erişim grubunda (Keychain.sharedGroup) tutulur. App Group kullanılmaz: grup kimliği
/// Apple geliştirici portalında elle açılmak zorunda ve CI'daki API anahtarlı imzalama onu açamıyor
/// (TestFlight "No profiles ... Authentication failed" ile düşüyordu).
enum SharedStore {
    private static let accountKey = "widget.account"
    private static let snapshotKey = "widget.snapshot"

    struct Account: Codable, Equatable {
        var address: String
        var demo: Bool
    }

    private static func load<T: Decodable>(_ key: String) -> T? {
        Keychain.get(key).flatMap { try? JSONDecoder().decode(T.self, from: Data($0.utf8)) }
    }

    private static func save<T: Encodable>(_ value: T?, _ key: String) {
        if let value, let data = try? JSONEncoder().encode(value), let text = String(data: data, encoding: .utf8) {
            Keychain.set(text, for: key)
        } else {
            Keychain.delete(key)
        }
    }

    static var account: Account? {
        get { load(accountKey) }
        set {
            save(newValue, accountKey)
            if newValue == nil { Keychain.delete(snapshotKey) }
        }
    }

    static var snapshot: WidgetSnapshot? {
        get { load(snapshotKey) }
        set { save(newValue, snapshotKey) }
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
