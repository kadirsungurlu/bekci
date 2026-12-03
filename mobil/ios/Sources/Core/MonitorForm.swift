import Foundation

// İzleyici ekle/düzenle formu (MOBIL-TASARIM-2 3.1, 7 "İzleyici düzenle").
// Tam form: HTTP(S), anahtar kelime (http + keyword), TCP, ping, DNS. Diğer türlerde
// yalnız temel alanlar; gelişmiş alanlar gönderilmez, panel (523 P11) korur.

/// Formun tür seçimi. Anahtar kelime panelde ayrı tür değil: http + config.keyword.
enum MonitorKind: String, CaseIterable, Identifiable {
    case http, keyword, tcp, ping, dns, push, other
    var id: String { rawValue }

    /// Eklemede sunulan türler (diğerleri panelde eklenir).
    static let addable: [MonitorKind] = [.http, .keyword, .tcp, .ping, .dns, .push]

    var full: Bool { [.http, .keyword, .tcp, .ping, .dns].contains(self) }
    var panelType: String {
        switch self {
        case .keyword: return "http"
        case .other: return ""
        default: return rawValue
        }
    }
    var title: String {
        switch self {
        case .http: return "HTTP(S)"
        case .keyword: return L("form.kind.keyword")
        case .tcp: return "TCP"
        case .ping: return "Ping"
        case .dns: return "DNS"
        case .push: return "Push"
        case .other: return ""
        }
    }

    static func of(type: String, config: [String: Any]) -> MonitorKind {
        switch type {
        case "http":
            let kw = (config["keyword"] as? String) ?? ""
            return kw.isEmpty ? .http : .keyword
        case "tcp": return .tcp
        case "ping": return .ping
        case "dns": return .dns
        case "push": return .push
        default: return .other
        }
    }
}

/// GET /api/monitors/{id}: formun ihtiyaç duyduğu alanlar (config ham sözlük olarak).
struct MonitorEditData {
    var id: Int
    var name: String
    var type: String
    var interval: Int
    var timeout: Int
    var retryInterval: Int
    var maxRetries: Int
    var resendEvery: Int
    var upsideDown: Bool
    var slowMs: Int
    var target: String
    var config: [String: Any]
    var notificationIds: [Int]
    var tags: [MonitorTagRef]
    var locations: LocationSetup?

    static func decode(_ data: Data) throws -> MonitorEditData {
        guard let root = try JSONSerialization.jsonObject(with: data) as? [String: Any] else { throw BekciError.decoding }
        // Ayrıntı yanıtı {monitor: {...}, ...} ya da düz izleyici olabilir.
        let m = (root["monitor"] as? [String: Any]) ?? root
        func int(_ k: String) -> Int { (m[k] as? NSNumber)?.intValue ?? 0 }
        guard let id = (m["id"] as? NSNumber)?.intValue else { throw BekciError.decoding }
        var tags: [MonitorTagRef] = []
        for t in (m["tags"] as? [[String: Any]]) ?? [] {
            if let tid = (t["id"] as? NSNumber)?.intValue {
                tags.append(MonitorTagRef(id: tid, name: (t["name"] as? String) ?? "", value: t["value"] as? String))
            }
        }
        var loc: LocationSetup?
        if let l = m["locations"] as? [String: Any] {
            loc = LocationSetup(includeLocal: (l["include_local"] as? Bool) ?? true,
                                probeIds: ((l["probe_ids"] as? [NSNumber]) ?? []).map(\.intValue),
                                downWhen: (l["down_when"] as? String) ?? "any",
                                notifyPartial: (l["notify_partial"] as? Bool) ?? false)
        }
        return MonitorEditData(id: id, name: (m["name"] as? String) ?? "", type: (m["type"] as? String) ?? "",
                               interval: int("interval"), timeout: int("timeout"), retryInterval: int("retry_interval"),
                               maxRetries: int("max_retries"), resendEvery: int("resend_every"),
                               upsideDown: (m["upside_down"] as? Bool) ?? false, slowMs: int("slow_ms"),
                               target: (m["target"] as? String) ?? "", config: (m["config"] as? [String: Any]) ?? [:],
                               notificationIds: ((m["notification_ids"] as? [NSNumber]) ?? []).map(\.intValue),
                               tags: tags, locations: loc)
    }
}

/// PUT /api/monitors/{id}/locations gövdesi; GET /api/monitors/{id} "locations".
struct LocationSetup: Codable, Equatable {
    var includeLocal: Bool
    var probeIds: [Int]
    var downWhen: String
    var notifyPartial: Bool
    enum CodingKeys: String, CodingKey {
        case includeLocal = "include_local", probeIds = "probe_ids", downWhen = "down_when", notifyPartial = "notify_partial"
    }
}

/// GET /api/notifications satırı (config okunmaz).
struct ChannelOption: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var type: String
    var isDefault: Bool?
    var active: Bool?
}

/// GET /api/probes satırı.
struct ProbeOption: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var active: Bool?
}

/// GET /api/tags satırı.
struct TagOption: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var color: String?
}

/// Formun düzenlenebilir hâli.
struct MonitorDraft: Equatable {
    var kind: MonitorKind = .http
    var name = ""
    var url = "https://"
    var accepted = "200-299"
    var keyword = ""
    var keywordInvert = false
    var host = ""
    var port = ""
    var recordType = "A"
    var dnsServer = ""
    var expected = ""
    var interval = 60
    var timeout = 10
    var channels: Set<Int> = []
    var tags: [MonitorTagRef] = []
    var location: LocationSetup?

    static let acceptedPresets = ["200-299", "200-399", "200", "200-499"]
    static let recordTypes = ["A", "AAAA", "CNAME", "MX", "NS", "TXT", "SOA", "SRV", "CAA", "PTR"]
    static let intervalSteps = [5, 10, 15, 20, 30, 45, 60, 90, 120, 180, 300, 600, 900, 1800, 3600]
    static let timeoutSteps = [1, 2, 3, 5, 8, 10, 15, 20, 30, 45, 60, 90, 120, 180, 300]

    init() {}

    init(from d: MonitorEditData) {
        kind = MonitorKind.of(type: d.type, config: d.config)
        name = d.name
        let c = d.config
        url = (c["url"] as? String) ?? ""
        if let codes = c["accepted_codes"] as? [String], !codes.isEmpty { accepted = codes.joined(separator: ", ") }
        keyword = (c["keyword"] as? String) ?? ""
        keywordInvert = (c["keyword_invert"] as? Bool) ?? false
        host = (c["host"] as? String) ?? ""
        if let p = (c["port"] as? NSNumber)?.intValue, p > 0 { port = String(p) }
        recordType = (c["record_type"] as? String).flatMap { $0.isEmpty ? nil : $0 } ?? "A"
        dnsServer = (c["server"] as? String) ?? ""
        expected = (c["expected"] as? String) ?? ""
        interval = d.interval > 0 ? d.interval : 60
        timeout = d.timeout > 0 ? d.timeout : 10
        channels = Set(d.notificationIds)
        tags = d.tags
        location = d.locations
    }

    /// Yalnız formun yönettiği config alanları (PUT'ta panel eksikleri eski kayıttan tamamlar).
    var config: [String: Any] {
        switch kind {
        case .http, .keyword:
            var c: [String: Any] = ["url": url.trimmingCharacters(in: .whitespaces)]
            let codes = accepted.split(whereSeparator: { $0 == "," || $0 == " " }).map(String.init).filter { !$0.isEmpty }
            c["accepted_codes"] = codes.isEmpty ? ["200-299"] : codes
            c["keyword"] = kind == .keyword ? keyword : ""
            if kind == .keyword { c["keyword_invert"] = keywordInvert }
            return c
        case .tcp:
            return ["host": host.trimmingCharacters(in: .whitespaces), "port": Int(port) ?? 0]
        case .ping:
            return ["host": host.trimmingCharacters(in: .whitespaces)]
        case .dns:
            return ["host": host.trimmingCharacters(in: .whitespaces), "record_type": recordType,
                    "server": dnsServer.trimmingCharacters(in: .whitespaces), "expected": expected]
        case .push, .other:
            return [:]
        }
    }

    /// İstemci tarafı denetim; hata alanı ve metni.
    func validate() -> FormFieldError? {
        if name.trimmingCharacters(in: .whitespaces).isEmpty { return FormFieldError(field: .name, message: L("form.err.name")) }
        switch kind {
        case .http, .keyword:
            let u = url.trimmingCharacters(in: .whitespaces)
            if URL(string: u)?.host == nil || !(u.hasPrefix("http://") || u.hasPrefix("https://")) {
                return FormFieldError(field: .target, message: L("form.err.url"))
            }
            if kind == .keyword && keyword.isEmpty { return FormFieldError(field: .keyword, message: L("form.err.keyword")) }
        case .tcp:
            if host.trimmingCharacters(in: .whitespaces).isEmpty { return FormFieldError(field: .target, message: L("form.err.host")) }
            guard let p = Int(port), (1...65535).contains(p) else { return FormFieldError(field: .port, message: L("form.err.port")) }
        case .ping, .dns:
            if host.trimmingCharacters(in: .whitespaces).isEmpty { return FormFieldError(field: .target, message: L("form.err.host")) }
        case .push, .other:
            break
        }
        if timeout > interval { return FormFieldError(field: .timeout, message: L("form.err.timeoutLong")) }
        return nil
    }

    /// Bir sonraki/önceki basamak (değer listede yoksa en yakından devam eder).
    static func step(_ v: Int, in steps: [Int], up: Bool) -> Int {
        if up { return steps.first { $0 > v } ?? v }
        return steps.last { $0 < v } ?? v
    }
}

enum FormField: Hashable { case name, target, port, keyword, interval, timeout, channels, general }

struct FormFieldError: Equatable {
    var field: FormField
    var message: String

    /// Panelin düz hata metnini ilgili alana yerleştirir (panel alan kodu döndürmez).
    static func fromServer(_ message: String) -> FormFieldError {
        let m = message.lowercased(with: Locale(identifier: "tr_TR"))
        let field: FormField
        if m.hasPrefix("ad ") || m.hasPrefix("name") || m.contains("aynı ad") || m.contains("same name") {
            field = .name
        } else if m.contains("zaman aşımı") || m.contains("timeout") {
            field = .timeout
        } else if m.contains("aralığ") || m.contains("interval") {
            field = .interval
        } else if m.contains("kanal") || m.contains("channel") {
            field = .channels
        } else if m.contains("port") {
            field = .port
        } else if m.contains("kelime") || m.contains("keyword") {
            field = .keyword
        } else if m.contains("url") || m.contains("adres") || m.contains("host") || m.contains("sunucu") || m.contains("address") {
            field = .target
        } else {
            field = .general
        }
        return FormFieldError(field: field, message: message)
    }
}

/// POST/PUT /api/monitors gövdesi. Düzenlemede yalnız formun alanları gider.
struct MonitorSaveBody: Encodable {
    var fields: [String: Any]

    func encode(to encoder: Encoder) throws { try JSONAny(fields).encode(to: encoder) }

    static func make(draft d: MonitorDraft, creating: Bool, channelsKnown: Bool) -> MonitorSaveBody {
        var f: [String: Any] = ["name": d.name.trimmingCharacters(in: .whitespaces), "interval": d.interval, "timeout": d.timeout]
        if creating {
            f["type"] = d.kind.panelType
            f["retry_interval"] = d.interval
            f["max_retries"] = 0
        }
        if d.kind.full || creating { f["config"] = d.config }
        if channelsKnown { f["notification_ids"] = d.channels.sorted() }
        return MonitorSaveBody(fields: f)
    }
}

private struct JSONAny: Encodable {
    let v: Any
    init(_ v: Any) { self.v = v }
    func encode(to encoder: Encoder) throws {
        switch v {
        case let d as [String: Any]:
            var c = encoder.container(keyedBy: DynKey.self)
            for (k, x) in d { try c.encode(JSONAny(x), forKey: DynKey(k)) }
        case let a as [Any]:
            var c = encoder.unkeyedContainer()
            for x in a { try c.encode(JSONAny(x)) }
        default:
            var c = encoder.singleValueContainer()
            if let n = v as? NSNumber {
                if CFGetTypeID(n) == CFBooleanGetTypeID() { try c.encode(n.boolValue) }
                else if CFNumberIsFloatType(n) { try c.encode(n.doubleValue) }
                else { try c.encode(n.int64Value) }
            } else if let s = v as? String { try c.encode(s) }
            else if let b = v as? Bool { try c.encode(b) }
            else if let i = v as? Int { try c.encode(i) }
            else { try c.encodeNil() }
        }
    }
}

private struct DynKey: CodingKey {
    var stringValue: String
    var intValue: Int? { nil }
    init(_ s: String) { stringValue = s }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

/// Seçenek listeleri (kanal, nokta, etiket) 5 dakikalık önbellek.
@MainActor
final class FormOptionsCache {
    static let shared = FormOptionsCache()
    struct Options { var channels: [ChannelOption]?; var probes: [ProbeOption]?; var tags: [TagOption]? }
    private var value: Options?
    private var at = Date.distantPast
    private var owner = ""

    func get(owner: String) -> Options? {
        guard owner == self.owner, Date().timeIntervalSince(at) < 300 else { return nil }
        return value
    }
    func put(_ o: Options, owner: String) { value = o; at = Date(); self.owner = owner }
    func clear() { value = nil }
}

/// Form uçları. Ayrı protokol: widget hedefi Client.swift'i derler ama bu dosyayı derlemez.
protocol MonitorFormAPI {
    func monitorEdit(id: Int) async throws -> MonitorEditData
    func channelOptions() async throws -> [ChannelOption]
    func probeOptions() async throws -> [ProbeOption]
    func tagOptions() async throws -> [TagOption]
    /// POST (id nil) ya da PUT; kaydedilen izleyicinin kimliğini döndürür.
    func saveMonitor(id: Int?, body: MonitorSaveBody) async throws -> Int
    func setMonitorTags(id: Int, tags: [MonitorTagRef]) async throws
    func setMonitorLocations(id: Int, setup: LocationSetup) async throws
}

extension BekciClient: MonitorFormAPI {
    func monitorEdit(id: Int) async throws -> MonitorEditData {
        try MonitorEditData.decode(try await request("GET", "/api/monitors/\(id)"))
    }
    func channelOptions() async throws -> [ChannelOption] { try await get("/api/notifications") }
    func probeOptions() async throws -> [ProbeOption] { try await get("/api/probes") }
    func tagOptions() async throws -> [TagOption] { try await get("/api/tags") }

    func saveMonitor(id: Int?, body: MonitorSaveBody) async throws -> Int {
        let data = try await request(id == nil ? "POST" : "PUT", id.map { "/api/monitors/\($0)" } ?? "/api/monitors", body: body)
        return (try? MonitorEditData.decode(data).id) ?? id ?? 0
    }

    func setMonitorTags(id: Int, tags: [MonitorTagRef]) async throws {
        struct T: Encodable { var tag_id: Int; var value: String }
        _ = try await request("PUT", "/api/monitors/\(id)/tags", body: tags.map { T(tag_id: $0.id, value: $0.value ?? "") })
    }

    func setMonitorLocations(id: Int, setup: LocationSetup) async throws {
        _ = try await request("PUT", "/api/monitors/\(id)/locations", body: setup)
    }
}
