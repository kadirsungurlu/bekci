import Foundation
import CryptoKit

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
    case confirmRequired(String?) // 428: Face ID imzası gerekli; neden missing | invalid | expired | replay | no_key
}

/// Tehlikeli istek imzası (MOBIL-TASARIM-2 4.2, panel internal/api/mobile_confirm.go confirmMessage).
/// Metin: bekci-onay-v1\n<METHOD>\n<yol?sorgu>\n<unix>\n<sha256(gövde) hex>; başlık X-Bekci-Onay: v1.<unix>.<imza base64 DER>.
enum ConfirmSig {
    static let header = "X-Bekci-Onay"

    static func message(method: String, uri: String, unix: Int, body: Data) -> Data {
        let sum = SHA256.hash(data: body).map { String(format: "%02x", $0) }.joined()
        return Data("bekci-onay-v1\n\(method)\n\(uri)\n\(unix)\n\(sum)".utf8)
    }

    static func headerValue(unix: Int, signature: Data) -> String {
        "v1.\(unix).\(signature.base64EncodedString())"
    }
}

/// İmzayı üreten taraf (uygulamada Secure Enclave anahtarı, Face ID ister). DER ECDSA P-256 / SHA-256 döner.
protocol ConfirmSigner {
    func sign(_ message: Data) async throws -> Data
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
    /// Elle olay (features.manual_incident): aç, düzenle, güncelleme yaz, sil (imzalı).
    func createIncident(_ body: ManualIncidentBody) async throws -> Incident
    func updateIncident(id: Int, _ body: ManualIncidentBody) async throws -> Incident
    func addIncidentUpdate(id: Int, state: String, body: String) async throws
    func deleteIncident(id: Int, signer: ConfirmSigner?) async throws
    /// GET /api/status-pages (editör+): elle olayın bağlanacağı sayfa.
    func statusPages() async throws -> [StatusPageBrief]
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
    /// Canlı Etkinlik belirteci (545): type "activity_start" (incidentId nil) ya da "activity".
    func registerActivity(token: String, env: String, type: String, incidentId: Int?) async throws
    func revokeDevice(id: Int) async throws
    /// GET /api/mobile/devices (features.mobile_manage).
    func mobileDevices() async throws -> [MobileDeviceItem]
    /// Başka bir cihazı kaldırır; imza varsa X-Bekci-Onay taşır.
    func revokeOtherDevice(id: Int, signer: ConfirmSigner?) async throws
    /// POST /api/mobile/devices/current/manage {on, password}; açma yönü imzalı.
    func setManage(on: Bool, password: String, signer: ConfirmSigner?) async throws -> MobileDeviceItem?
    /// POST /api/mobile/devices/current/key {key, password}: biyometri değişince yeni anahtar.
    func registerConfirmKey(key: String, password: String) async throws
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

    /// Şifresiz adres mi (giriş ekranı uyarı + onay ister; güvenlik 3/3 D8).
    static func isInsecure(_ url: URL) -> Bool { url.scheme?.lowercased() == "http" }

    /// Aynı köken: şema, ana makine ve kapı aynı (kapı yoksa şemanın varsayılanı).
    static func sameOrigin(_ a: URL, _ b: URL) -> Bool {
        func port(_ u: URL) -> Int? { u.port ?? (u.scheme?.lowercased() == "https" ? 443 : u.scheme?.lowercased() == "http" ? 80 : nil) }
        return a.scheme?.lowercased() == b.scheme?.lowercased()
            && a.host?.lowercased() == b.host?.lowercased()
            && port(a) == port(b)
    }
}

/// Panel isteklerinde yönlendirme yalnız aynı kökene izlenir: başka ana makineye (ya da https'ten
/// http'ye) giden 30x izlenmez, Authorization başlığı oraya taşınamaz (güvenlik 3/3 Ş2).
/// İzlenmeyen yönlendirme 30x yanıtı olarak döner ve hata gösterilir.
final class SameOriginRedirect: NSObject, URLSessionTaskDelegate, @unchecked Sendable {
    static let shared = SameOriginRedirect()

    func urlSession(_ session: URLSession, task: URLSessionTask, willPerformHTTPRedirection response: HTTPURLResponse,
                    newRequest request: URLRequest) async -> URLRequest? {
        guard let from = task.originalRequest?.url ?? response.url, let to = request.url,
              Wire.sameOrigin(from, to) else { return nil }
        return request
    }
}

struct BekciClient: PanelAPI {
    let baseURL: URL
    var token: String?
    var session: URLSession = .shared

    // MARK: Çekirdek

    func request(_ method: String, _ path: String, body: Encodable? = nil, signer: ConfirmSigner? = nil) async throws -> Data {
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
        if let signer {
            // Sunucu r.URL.RequestURI() ile karşılaştırır: yol + sorgu, gönderilen gövde baytı.
            var uri = url.path(percentEncoded: true)
            if let q = url.query { uri += "?" + q }
            let unix = Int(Date().timeIntervalSince1970)
            let sig = try await signer.sign(ConfirmSig.message(method: method, uri: uri, unix: unix, body: req.httpBody ?? Data()))
            req.setValue(ConfirmSig.headerValue(unix: unix, signature: sig), forHTTPHeaderField: ConfirmSig.header)
        }
        let data: Data
        let resp: URLResponse
        do {
            (data, resp) = try await session.data(for: req, delegate: SameOriginRedirect.shared)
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
        case 428:
            let body = try? Wire.decoder.decode(APIErrorBody.self, from: data)
            throw BekciError.confirmRequired(body?.reason)
        case 429:
            throw BekciError.rateLimited
        default:
            let body = try? Wire.decoder.decode(APIErrorBody.self, from: data)
            throw BekciError.server(body?.error ?? "HTTP \(http.statusCode)")
        }
    }

    func get<T: Decodable>(_ path: String) async throws -> T {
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
            guard let (data, resp) = try? await session.data(for: req, delegate: SameOriginRedirect.shared), let http = resp as? HTTPURLResponse,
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
        /// watch | respond | manage (yeni panel); eski panel yok sayar, read_only'ye bakar.
        var access: String? = nil
        /// Secure Enclave açık anahtarı, SPKI base64 (features.confirm_sig).
        var confirmKey: String? = nil
        enum CodingKeys: String, CodingKey {
            case username, password, platform, locale
            case deviceName = "device_name"
            case appVersion = "app_version"
            case readOnly = "read_only"
            case access
            case confirmKey = "confirm_key"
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
        /// watch | respond | manage (yeni panel); eski panel yok sayar, read_only'ye bakar.
        var access: String? = nil
        /// Secure Enclave açık anahtarı, SPKI base64 (features.confirm_sig).
        var confirmKey: String? = nil
        enum CodingKeys: String, CodingKey {
            case challenge, code, platform, locale
            case deviceName = "device_name"
            case appVersion = "app_version"
            case readOnly = "read_only"
            case access
            case confirmKey = "confirm_key"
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

    func createIncident(_ body: ManualIncidentBody) async throws -> Incident {
        let data = try await request("POST", "/api/incidents", body: body)
        return try Wire.decoder.decode(Incident.self, from: data)
    }

    func updateIncident(id: Int, _ body: ManualIncidentBody) async throws -> Incident {
        let data = try await request("PUT", "/api/incidents/\(id)", body: body)
        return try Wire.decoder.decode(Incident.self, from: data)
    }

    func addIncidentUpdate(id: Int, state: String, body: String) async throws {
        _ = try await request("POST", "/api/incidents/\(id)/updates", body: ["state": state, "body": body])
    }

    func deleteIncident(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/incidents/\(id)", signer: signer)
    }

    func statusPages() async throws -> [StatusPageBrief] { try await get("/api/status-pages") }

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

    func registerActivity(token: String, env: String, type: String, incidentId: Int?) async throws {
        struct Body: Encodable {
            var token: String
            var env: String
            var type: String
            var incidentId: Int?
            enum CodingKeys: String, CodingKey { case token, env, type, incidentId = "incident_id" }
        }
        _ = try await request("POST", "/api/mobile/push", body: Body(token: token, env: env, type: type, incidentId: incidentId))
    }

    func revokeDevice(id: Int) async throws {
        _ = try await request("DELETE", "/api/mobile/devices/\(id)")
    }

    func mobileDevices() async throws -> [MobileDeviceItem] { try await get("/api/mobile/devices") }

    func revokeOtherDevice(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/mobile/devices/\(id)", signer: signer)
    }

    func setManage(on: Bool, password: String, signer: ConfirmSigner?) async throws -> MobileDeviceItem? {
        struct Body: Encodable { var on: Bool; var password: String }
        let data = try await request("POST", "/api/mobile/devices/current/manage",
                                     body: Body(on: on, password: password), signer: on ? signer : nil)
        return try? Wire.decoder.decode(MobileDeviceItem.self, from: data)
    }

    func registerConfirmKey(key: String, password: String) async throws {
        _ = try await request("POST", "/api/mobile/devices/current/key", body: ["key": key, "password": password])
    }
}

struct EmptyBody: Encodable {}

/// Var olan bir Encodable'ı kutular (protokol türü doğrudan kodlanamaz).
struct AnyEncodable: Encodable {
    private let encodeFunc: (Encoder) throws -> Void
    init(_ wrapped: Encodable) { encodeFunc = { try wrapped.encode(to: $0) } }
    func encode(to encoder: Encoder) throws { try encodeFunc(encoder) }
}
