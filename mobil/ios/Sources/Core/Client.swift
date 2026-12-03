import Foundation

enum BekciError: Error, Equatable {
    case invalidAddress
    case transport(String)
    case unauthorized          // 401: belirteç iptal edildi ya da hatalı giriş
    case forbidden(String?)    // 403: rol ya da kapsam yetmiyor
    case rateLimited
    case server(String)
    case incompatible          // panel bu uygulama sürümüyle uyumsuz
    case decoding
    case notFound              // 404: uç yok (eski panel)
}

/// Uygulamanın panelden ihtiyaç duyduğu her şey. Gerçek panel (BekciClient) ve örnek panel (DemoAPI) uygular.
protocol PanelAPI {
    func home() async throws -> Home
    /// GET /api/mobile/info (özellik algılama). Eski panelde features boş gelir.
    func panelInfo() async throws -> PanelInfo
    /// GET /api/mobile/more; yalnız features.mobile_more açıksa çağrılır.
    func more() async throws -> MoreInfo
    func incidents(limit: Int) async throws -> [Incident]
    func incidentDetail(id: Int) async throws -> IncidentDetail
    func ack(incidentId: Int) async throws
    func snooze(incidentId: Int, minutes: Int) async throws
    func servers() async throws -> [ServerItem]
    func server(id: Int) async throws -> ServerItem
    /// Sunucu + uyarı kuralları (eşik çizgileri için).
    func serverInfo(id: Int) async throws -> ServerDetailInfo
    /// range: 1h | 24h | 7d. lite=1 bilmeyen panel tam seri döner, aynı türe çözülür.
    func serverStats(id: Int, range: String) async throws -> ServerSeries
    func serverTimeline(id: Int) async throws -> [ServerTimelineEvent]
    func serverSecurity(id: Int) async throws -> ServerSecurityDetail
    func series24h(monitorId: Int) async throws -> [SeriesPoint]
    func monitors() async throws -> [MonitorItem]
    func monitor(id: Int) async throws -> MonitorDetail
    /// range: "7d" ya da "30d" (saatlik kovalar + p95).
    func seriesHourly(monitorId: Int, range: String) async throws -> HourlySeries
    func monitorIncidents(monitorId: Int) async throws -> [Incident]
    func quickMaintenance(minutes: Int, title: String) async throws
    func endMaintenance(id: Int) async throws
    func registerPush(token: String, env: String, locale: String) async throws
    func revokeDevice(id: Int) async throws
}

enum Wire {
    static var decoder: JSONDecoder {
        let d = JSONDecoder()
        d.keyDecodingStrategy = .convertFromSnakeCase
        return d
    }

    /// Kullanıcının yazdığı adresi https adresine çevirir; yalnız ana makine ve kapı bırakılır.
    static func normalizeAddress(_ raw: String) -> URL? {
        var s = raw.trimmingCharacters(in: .whitespacesAndNewlines)
        if s.isEmpty { return nil }
        if !s.contains("://") { s = "https://" + s }
        while s.hasSuffix("/") { s.removeLast() }
        guard var c = URLComponents(string: s), let host = c.host, !host.isEmpty,
              c.scheme == "https" || c.scheme == "http" else { return nil }
        c.path = ""
        c.query = nil
        c.fragment = nil
        c.user = nil
        c.password = nil
        return c.url
    }
}

struct BekciClient: PanelAPI {
    let baseURL: URL
    var token: String?
    var session: URLSession = .shared

    // MARK: Çekirdek

    private func request(_ method: String, _ path: String, body: Encodable? = nil) async throws -> Data {
        guard let url = URL(string: path, relativeTo: baseURL)?.absoluteURL else { throw BekciError.invalidAddress }
        var req = URLRequest(url: url, timeoutInterval: 20)
        req.httpMethod = method
        req.setValue("1", forHTTPHeaderField: "X-Uptime")
        req.setValue("application/json", forHTTPHeaderField: "Accept")
        if let t = token { req.setValue("Bearer " + t, forHTTPHeaderField: "Authorization") }
        if let body {
            req.setValue("application/json", forHTTPHeaderField: "Content-Type")
            req.httpBody = try JSONEncoder().encode(AnyEncodable(body))
        }
        let data: Data
        let resp: URLResponse
        do {
            (data, resp) = try await session.data(for: req)
        } catch {
            throw BekciError.transport((error as NSError).localizedDescription)
        }
        guard let http = resp as? HTTPURLResponse else { throw BekciError.transport("") }
        switch http.statusCode {
        case 200..<300:
            return data
        case 401:
            throw BekciError.unauthorized
        case 403:
            let body = try? Wire.decoder.decode(APIErrorBody.self, from: data)
            throw BekciError.forbidden(body?.code)
        case 404:
            throw BekciError.notFound
        case 429:
            throw BekciError.rateLimited
        default:
            let body = try? Wire.decoder.decode(APIErrorBody.self, from: data)
            throw BekciError.server(body?.error ?? "HTTP \(http.statusCode)")
        }
    }

    private func get<T: Decodable>(_ path: String) async throws -> T {
        let data = try await request("GET", path)
        do { return try Wire.decoder.decode(T.self, from: data) } catch { throw BekciError.decoding }
    }

    // MARK: Giriş (kimliksiz uçlar)

    func info() async throws -> PanelInfo { try await get("/api/mobile/info") }

    /// Panel mobil uç noktalarını bilmiyor ama ayakta mı? Ayaktaysa bilinen sürümü de döndürür.
    func healthz() async -> (alive: Bool, version: String?) {
        for path in ["/healthz", "/"] {
            guard let url = URL(string: path, relativeTo: baseURL)?.absoluteURL else { continue }
            var req = URLRequest(url: url, timeoutInterval: 10)
            req.setValue("1", forHTTPHeaderField: "X-Uptime")
            guard let (data, resp) = try? await session.data(for: req), let http = resp as? HTTPURLResponse,
                  (200..<400).contains(http.statusCode) else { continue }
            struct H: Decodable { var version: String? }
            return (true, (try? JSONDecoder().decode(H.self, from: data))?.version)
        }
        return (false, nil)
    }

    struct LoginBody: Encodable {
        var username: String
        var password: String
        var deviceName: String
        var platform = "ios"
        var appVersion: String
        var locale: String
        var readOnly: Bool
        enum CodingKeys: String, CodingKey {
            case username, password, platform, locale
            case deviceName = "device_name"
            case appVersion = "app_version"
            case readOnly = "read_only"
        }
    }

    struct TwoFactorBody: Encodable {
        var challenge: String
        var code: String
        var deviceName: String
        var platform = "ios"
        var appVersion: String
        var locale: String
        var readOnly: Bool
        enum CodingKeys: String, CodingKey {
            case challenge, code, platform, locale
            case deviceName = "device_name"
            case appVersion = "app_version"
            case readOnly = "read_only"
        }
    }

    enum LoginOutcome {
        case done(LoginResult)
        case twoFactor(String)
    }

    func login(_ body: LoginBody) async throws -> LoginOutcome {
        let data = try await postRaw("/api/mobile/login", body)
        if let ch = try? Wire.decoder.decode(TwoFactorChallenge.self, from: data), ch.twoFactorRequired {
            return .twoFactor(ch.challenge)
        }
        do { return .done(try Wire.decoder.decode(LoginResult.self, from: data)) } catch { throw BekciError.decoding }
    }

    func login2FA(_ body: TwoFactorBody) async throws -> LoginResult {
        let data = try await postRaw("/api/mobile/login/2fa", body)
        do { return try Wire.decoder.decode(LoginResult.self, from: data) } catch { throw BekciError.decoding }
    }

    private func postRaw(_ path: String, _ body: Encodable) async throws -> Data {
        try await request("POST", path, body: body)
    }

    // MARK: PanelAPI

    func home() async throws -> Home { try await get("/api/mobile/home") }

    func panelInfo() async throws -> PanelInfo { try await info() }

    func more() async throws -> MoreInfo { try await get("/api/mobile/more") }

    func incidents(limit: Int) async throws -> [Incident] { try await get("/api/incidents?limit=\(limit)") }

    func incidentDetail(id: Int) async throws -> IncidentDetail { try await get("/api/incidents/\(id)") }

    func ack(incidentId: Int) async throws {
        _ = try await request("POST", "/api/incidents/\(incidentId)/ack", body: EmptyBody())
    }

    func snooze(incidentId: Int, minutes: Int) async throws {
        _ = try await request("POST", "/api/incidents/\(incidentId)/snooze", body: ["minutes": minutes])
    }

    func servers() async throws -> [ServerItem] {
        let r: ServersResponse = try await get("/api/servers")
        return r.servers
    }

    func server(id: Int) async throws -> ServerItem { try await get("/api/servers/\(id)") }

    func serverInfo(id: Int) async throws -> ServerDetailInfo { try await get("/api/servers/\(id)") }

    func serverStats(id: Int, range: String) async throws -> ServerSeries {
        try await get("/api/servers/\(id)/stats?range=\(range)&lite=1")
    }

    func serverTimeline(id: Int) async throws -> [ServerTimelineEvent] {
        let r: ServerTimeline = try await get("/api/servers/\(id)/timeline?limit=20")
        return r.events
    }

    func serverSecurity(id: Int) async throws -> ServerSecurityDetail { try await get("/api/servers/\(id)/security") }

    func monitors() async throws -> [MonitorItem] { try await get("/api/monitors") }

    func monitor(id: Int) async throws -> MonitorDetail { try await get("/api/monitors/\(id)") }

    func seriesHourly(monitorId: Int, range: String) async throws -> HourlySeries {
        try await get("/api/monitors/\(monitorId)/series?range=\(range)")
    }

    func monitorIncidents(monitorId: Int) async throws -> [Incident] {
        try await get("/api/monitors/\(monitorId)/incidents?limit=5")
    }

    func series24h(monitorId: Int) async throws -> [SeriesPoint] {
        let r: SeriesResponse = try await get("/api/monitors/\(monitorId)/series?range=24h")
        return r.points
    }

    func quickMaintenance(minutes: Int, title: String) async throws {
        struct Body: Encodable {
            var title: String
            var minutes: Int
            var allMonitors = true
            var allServers = true
            enum CodingKeys: String, CodingKey {
                case title, minutes
                case allMonitors = "all_monitors"
                case allServers = "all_servers"
            }
        }
        _ = try await request("POST", "/api/mobile/maintenance", body: Body(title: title, minutes: minutes))
    }

    func endMaintenance(id: Int) async throws {
        _ = try await request("POST", "/api/maintenance/\(id)/end", body: EmptyBody())
    }

    func registerPush(token: String, env: String, locale: String) async throws {
        _ = try await request("POST", "/api/mobile/push", body: ["token": token, "env": env, "locale": locale])
    }

    func revokeDevice(id: Int) async throws {
        _ = try await request("DELETE", "/api/mobile/devices/\(id)")
    }
}

struct EmptyBody: Encodable {}

/// Var olan bir Encodable'ı kutular (protokol türü doğrudan kodlanamaz).
struct AnyEncodable: Encodable {
    private let encodeFunc: (Encoder) throws -> Void
    init(_ wrapped: Encodable) { encodeFunc = { try wrapped.encode(to: $0) } }
    func encode(to encoder: Encoder) throws { try encodeFunc(encoder) }
}
