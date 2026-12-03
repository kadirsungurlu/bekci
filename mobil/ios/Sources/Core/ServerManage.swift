import Foundation

// Sunucu yönetimi (540, MOBIL-TASARIM-2 3.1 Sunucular): uyarı kuralları, kanal ataması,
// sertifika onayı, denetimler. Panel features.server_manage ile bildirir; yoksa ekranlar gizli.

/// Kural metriğinin birimi ve sınırları (panel servers.ThresholdRange, MinutesUnused, Thresholdless ile aynı).
enum RuleMetric {
    /// Eklemede seçilebilen metrikler (eşikli, sık kullanılan).
    static let addable = ["cpu", "mem", "disk", "swap", "load", "temp", "inode", "net", "offline"]

    static func name(_ m: String) -> String {
        let key = "rule.metric." + m
        return NSLocalizedString(key, comment: "") == key ? m : L(key)
    }

    static func thresholdless(_ m: String) -> Bool {
        ["offline", "container", "reboot", "av_off", "firewall_off", "wu_failed"].contains(m)
    }

    static func minutesUnused(_ m: String) -> Bool {
        ["reboot", "disk_forecast", "sec_updates_age", "reboot_required", "av_signature_age", "av_off", "firewall_off", "wu_failed"].contains(m)
    }

    /// Yüzde metrikleri: eşik 1-100, 24 saatlik grafik cpu/mem/disk için var.
    static func isPercent(_ m: String) -> Bool { ["cpu", "mem", "disk", "swap", "inode", "disk_fast"].contains(m) }

    static func range(_ m: String) -> ClosedRange<Double> {
        switch m {
        case "load": return 0.01...100
        case "temp": return 1...150
        case "net": return 0.1...1_000_000
        case "disk_forecast", "sec_updates_age", "reboot_required", "av_signature_age": return 1...365
        case "auth_failed": return 1...1_000_000
        case "zombies": return 1...100_000
        default: return 1...100
        }
    }

    /// Eşik metni: "%85", "2,5 x çekirdek", "70 °C", "7 gün".
    static func value(_ m: String, _ v: Double) -> String {
        let n = v.formatted(.number.precision(.fractionLength(0...2)))
        switch m {
        case "load": return L("rule.unit.load", n)
        case "temp": return L("rule.unit.temp", n)
        case "net": return L("rule.unit.net", n)
        case "disk_forecast", "sec_updates_age", "reboot_required", "av_signature_age": return L("rule.unit.days", n)
        case "auth_failed", "zombies": return n
        default: return L("fmt.percent", Int(v.rounded()))
        }
    }

    /// 24 saatlik seri hangi alandan (yalnız cpu, mem, disk gelir).
    static func seriesKey(_ m: String) -> KeyPath<ServerSeriesPoint, Double?>? {
        switch m {
        case "cpu": return \.cpu
        case "mem", "memory": return \.mem
        case "disk": return \.disk
        default: return nil
        }
    }
}

/// PUT /api/servers/{id}/alerts gövdesindeki kural (panel alertInput).
struct RuleInput: Encodable, Equatable, Identifiable {
    var metric: String
    var mount: String
    var threshold: Double
    var warnThreshold: Double
    var minutes: Int
    var active: Bool
    var below: Bool = false
    /// Liste içinde kararlı kimlik (metrik + bölüm benzersiz).
    var id: String { metric + "\u{0}" + mount }

    init(metric: String, mount: String = "", threshold: Double, warnThreshold: Double = 0, minutes: Int, active: Bool) {
        self.metric = metric; self.mount = mount; self.threshold = threshold
        self.warnThreshold = warnThreshold; self.minutes = minutes; self.active = active
    }

    init(_ r: ServerAlertRule) {
        self.init(metric: r.metric, mount: r.mount ?? "", threshold: r.threshold, warnThreshold: r.warnThreshold ?? 0,
                  minutes: r.minutes ?? 1, active: r.active ?? true)
    }

    var rule: ServerAlertRule {
        ServerAlertRule(metric: metric, threshold: threshold, warnThreshold: warnThreshold, mount: mount, active: active, firing: false, minutes: minutes)
    }

    /// "%85 üstünde 10 dk" gibi özet.
    var summary: String {
        var p: [String] = []
        if !RuleMetric.thresholdless(metric) {
            if warnThreshold > 0 { p.append(L("rule.warnAbove", RuleMetric.value(metric, warnThreshold))) }
            p.append(L(below ? "rule.below" : "rule.above", RuleMetric.value(metric, threshold)))
        }
        if !RuleMetric.minutesUnused(metric) { p.append(L("rule.forMinutes", minutes)) }
        return p.joined(separator: ", ")
    }

    var title: String {
        mount.isEmpty ? RuleMetric.name(metric) : RuleMetric.name(metric) + " " + mount
    }

    private enum CodingKeys: String, CodingKey {
        case metric, mount, threshold, minutes, active, below
        case warnThreshold = "warn_threshold"
    }
}

/// Sunucunun kanal bağı (notification_bindings): level "" tümü, warning, critical.
struct ChannelBinding: Codable, Equatable {
    var notificationId: Int
    var level: String

    private enum CodingKeys: String, CodingKey {
        case notificationId = "notification_id", level
    }

    // Wire.decoder snake_case'i kendisi çevirir; açık anahtar kodlamada kullanılır.
    init(notificationId: Int, level: String) { self.notificationId = notificationId; self.level = level }
    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: BindingKey.self)
        notificationId = try c.decode(Int.self, forKey: BindingKey("notificationId"))
        level = (try? c.decodeIfPresent(String.self, forKey: BindingKey("level"))) ?? ""
    }
}

private struct BindingKey: CodingKey {
    var stringValue: String
    var intValue: Int? { nil }
    init(_ s: String) { stringValue = s }
    init?(stringValue: String) { self.stringValue = stringValue }
    init?(intValue: Int) { nil }
}

/// GET /api/notifications satırı (yalnız ad, tür, açık; gizli değerler okunmaz).
struct ChannelBrief: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var type: String?
    var active: Bool?
}

/// Envanter sertifikası (GET /api/servers/{id}/inventory certs[]).
struct ServerCert: Decodable, Equatable, Identifiable {
    var source: String?
    var location: String?
    var subject: String
    var sans: [String]?
    var issuer: String?
    var notAfter: Int
    var fingerprint: String
    var ignored: Bool?
    var id: String { fingerprint }

    func daysLeft(now: Int) -> Int { Int(floor(Double(notAfter - now) / 86400)) }
    var displayName: String { sans?.first ?? subject }
}

struct ServerInventoryCerts: Decodable, Equatable {
    var certs: [ServerCert]?
}

/// Denetim (GET /api/servers/{id}/checks checks[]).
struct ServerCheck: Decodable, Equatable, Identifiable {
    var name: String
    var source: String?
    var kind: String?
    var status: String?
    var message: String?
    var lastRun: Int?
    var enabled: Bool
    var interval: Int?
    var id: String { name }

    var tone: Tone {
        guard enabled else { return .idle }
        switch status {
        case "ok": return .ok
        case "warning": return .degraded
        case "critical": return .down
        default: return .idle
        }
    }
}

struct ServerChecks: Decodable, Equatable {
    var checks: [ServerCheck]
}

/// Sunucu ayrıntısının yönetim alanları (GET /api/servers/{id}: alerts, notification_bindings).
struct ServerManageInfo: Equatable {
    var rules: [RuleInput]
    var bindings: [ChannelBinding]
}

protocol ServerManageAPI {
    func serverManageInfo(id: Int) async throws -> ServerManageInfo
    func saveServerRules(id: Int, _ rules: [RuleInput]) async throws -> [RuleInput]
    func channels() async throws -> [ChannelBrief]
    func saveServerChannels(id: Int, _ bindings: [ChannelBinding]) async throws
    func serverCerts(id: Int) async throws -> [ServerCert]
    func setCertIgnored(id: Int, fingerprint: String, ignored: Bool) async throws
    func serverChecks(id: Int) async throws -> [ServerCheck]
    func setCheckEnabled(id: Int, name: String, enabled: Bool, signer: ConfirmSigner?) async throws
}

private struct ManageWire: Decodable {
    var alerts: [ServerAlertRule]?
    var notificationBindings: [ChannelBinding]?
}

extension BekciClient: ServerManageAPI {
    func serverManageInfo(id: Int) async throws -> ServerManageInfo {
        let w: ManageWire = try await get("/api/servers/\(id)")
        return ServerManageInfo(rules: (w.alerts ?? []).map(RuleInput.init), bindings: w.notificationBindings ?? [])
    }

    func saveServerRules(id: Int, _ rules: [RuleInput]) async throws -> [RuleInput] {
        struct Body: Encodable { var alerts: [RuleInput] }
        struct Out: Decodable { var alerts: [ServerAlertRule]? }
        let data = try await request("PUT", "/api/servers/\(id)/alerts", body: Body(alerts: rules))
        let out = try? Wire.decoder.decode(Out.self, from: data)
        return out?.alerts.map { $0.map(RuleInput.init) } ?? rules
    }

    func channels() async throws -> [ChannelBrief] { try await get("/api/notifications") }

    func saveServerChannels(id: Int, _ bindings: [ChannelBinding]) async throws {
        struct Body: Encodable {
            var b: [ChannelBinding]
            enum CodingKeys: String, CodingKey { case b = "notification_bindings" }
        }
        _ = try await request("PUT", "/api/servers/\(id)/notifications", body: Body(b: bindings))
    }

    func serverCerts(id: Int) async throws -> [ServerCert] {
        let r: ServerInventoryCerts = try await get("/api/servers/\(id)/inventory")
        return r.certs ?? []
    }

    func setCertIgnored(id: Int, fingerprint: String, ignored: Bool) async throws {
        let fp = fingerprint.addingPercentEncoding(withAllowedCharacters: .urlPathAllowed) ?? fingerprint
        _ = try await request("PUT", "/api/servers/\(id)/inventory/certs/\(fp)", body: ["ignored": ignored])
    }

    func serverChecks(id: Int) async throws -> [ServerCheck] {
        let r: ServerChecks = try await get("/api/servers/\(id)/checks")
        return r.checks
    }

    func setCheckEnabled(id: Int, name: String, enabled: Bool, signer: ConfirmSigner?) async throws {
        _ = try await request("PUT", "/api/servers/\(id)/checks/\(name)", body: ["enabled": enabled], signer: signer)
    }
}

// MARK: Örnek panel

/// Örnek panelin sunucu yönetimi verisi (bellekte; ekran görüntüsü testleri de kullanır).
final class DemoServerManage {
    var rules: [Int: [RuleInput]] = [:]
    var bindings: [Int: [ChannelBinding]] = [:]
    var ignored: Set<String> = []
    var checks: [Int: [ServerCheck]] = [:]

    static func defaultRules(diskFiring: Bool) -> [RuleInput] {
        [
            RuleInput(metric: "offline", threshold: 0, minutes: 3, active: true),
            RuleInput(metric: "cpu", threshold: 85, minutes: 10, active: true),
            RuleInput(metric: "mem", threshold: 90, minutes: 10, active: true),
            RuleInput(metric: "disk", threshold: 90, warnThreshold: diskFiring ? 0 : 80, minutes: 1, active: true),
            RuleInput(metric: "disk_forecast", threshold: 7, minutes: 1, active: true),
            RuleInput(metric: "reboot", threshold: 0, minutes: 1, active: true),
            RuleInput(metric: "sec_updates_age", threshold: 7, minutes: 1, active: true),
            RuleInput(metric: "zombies", threshold: 50, minutes: 10, active: false),
        ]
    }
}

extension DemoAPI: ServerManageAPI {
    func serverManageInfo(id: Int) async throws -> ServerManageInfo {
        let s = try await server(id: id)
        let rules = serverManage.rules[id] ?? DemoServerManage.defaultRules(diskFiring: s.firingList.contains("disk"))
        let b = serverManage.bindings[id] ?? [ChannelBinding(notificationId: 1, level: ""), ChannelBinding(notificationId: 3, level: "critical")]
        return ServerManageInfo(rules: rules, bindings: b)
    }

    func saveServerRules(id: Int, _ rules: [RuleInput]) async throws -> [RuleInput] {
        serverManage.rules[id] = rules
        return rules
    }

    func channels() async throws -> [ChannelBrief] {
        [ChannelBrief(id: 1, name: "Bekci iOS", type: "ios", active: true),
         ChannelBrief(id: 2, name: "E-posta: ekip", type: "email", active: true),
         ChannelBrief(id: 3, name: "Telegram nöbet", type: "telegram", active: true),
         ChannelBrief(id: 4, name: "Slack #ops", type: "slack", active: false)]
    }

    func saveServerChannels(id: Int, _ bindings: [ChannelBinding]) async throws {
        serverManage.bindings[id] = bindings
    }

    func serverCerts(id: Int) async throws -> [ServerCert] {
        let n = demoNow
        let host = (try? await server(id: id))?.host?.hostname ?? "sunucu"
        let list = [
            ServerCert(source: "file", location: "/etc/letsencrypt/live/\(host)/cert.pem", subject: "CN=\(host).kadir.app",
                       sans: ["\(host).kadir.app"], issuer: "Let's Encrypt R11", notAfter: n + 9 * 86400 + 3600, fingerprint: "a1\(id)f0"),
            ServerCert(source: "port", location: "127.0.0.1:8443", subject: "CN=panel.local", sans: ["panel.local"],
                       issuer: "panel.local", notAfter: n - 2 * 86400, fingerprint: "b2\(id)e1"),
            ServerCert(source: "file", location: "/etc/ssl/certs/api.pem", subject: "CN=api.kadir.app", sans: ["api.kadir.app"],
                       issuer: "Let's Encrypt R10", notAfter: n + 64 * 86400, fingerprint: "c3\(id)d2"),
        ]
        return list.map { c in var c = c; c.ignored = serverManage.ignored.contains(c.fingerprint); return c }
    }

    func setCertIgnored(id: Int, fingerprint: String, ignored: Bool) async throws {
        if ignored { serverManage.ignored.insert(fingerprint) } else { serverManage.ignored.remove(fingerprint) }
    }

    func serverChecks(id: Int) async throws -> [ServerCheck] {
        if let c = serverManage.checks[id] { return c }
        let n = demoNow
        return [
            ServerCheck(name: "mailq", source: "builtin", kind: "mailq", status: "ok", message: "Kuyrukta 3 ileti", lastRun: n - 140, enabled: true, interval: 300),
            ServerCheck(name: "yedek-gece", source: "builtin", kind: "backup_file", status: "warning", message: "En yeni yedek 27 saat önce", lastRun: n - 600, enabled: true, interval: 900),
            ServerCheck(name: "raid", source: "plugin", kind: nil, status: "ok", message: "md0 sağlam, 2/2 disk", lastRun: n - 60, enabled: true, interval: 300),
            ServerCheck(name: "mysql", source: "builtin", kind: "mysql", status: nil, message: "", lastRun: 0, enabled: false, interval: 60),
        ]
    }

    func setCheckEnabled(id: Int, name: String, enabled: Bool, signer: ConfirmSigner?) async throws {
        var list = try await serverChecks(id: id)
        if let i = list.firstIndex(where: { $0.name == name }) { list[i].enabled = enabled }
        serverManage.checks[id] = list
    }
}
