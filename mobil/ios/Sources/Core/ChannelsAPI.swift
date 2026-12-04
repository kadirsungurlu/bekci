import Foundation

/// JSON değeri (kanal config'i). Panel maskeli gönderir; uygulama yalnız gösterir ve test isteğinde aynen geri yollar.
enum JSONValue: Codable, Equatable {
    case null, bool(Bool), int(Int), double(Double), string(String)
    case array([JSONValue]), object([String: JSONValue])

    init(from decoder: Decoder) throws {
        let c = try decoder.singleValueContainer()
        if c.decodeNil() { self = .null }
        else if let b = try? c.decode(Bool.self) { self = .bool(b) }
        else if let i = try? c.decode(Int.self) { self = .int(i) }
        else if let d = try? c.decode(Double.self) { self = .double(d) }
        else if let s = try? c.decode(String.self) { self = .string(s) }
        else if let a = try? c.decode([JSONValue].self) { self = .array(a) }
        else { self = .object(try c.decode([String: JSONValue].self)) }
    }

    func encode(to encoder: Encoder) throws {
        var c = encoder.singleValueContainer()
        switch self {
        case .null: try c.encodeNil()
        case .bool(let b): try c.encode(b)
        case .int(let i): try c.encode(i)
        case .double(let d): try c.encode(d)
        case .string(let s): try c.encode(s)
        case .array(let a): try c.encode(a)
        case .object(let o): try c.encode(o)
        }
    }

    /// Satırda gösterilecek kısa metin (iç içe değerler sayıyla özetlenir).
    var display: String {
        switch self {
        case .null: return "-"
        case .bool(let b): return b ? L("channel.yes") : L("channel.no")
        case .int(let i): return "\(i)"
        case .double(let d): return String(d)
        case .string(let s): return s.isEmpty ? "-" : s
        case .array(let a): return a.allSatisfy { if case .string = $0 { return true } else { return false } }
            ? a.map(\.display).joined(separator: ", ") : L("channel.items", a.count)
        case .object(let o): return L("channel.fields", o.count)
        }
    }

    var isEmpty: Bool {
        switch self {
        case .null: return true
        case .string(let s): return s.isEmpty
        case .array(let a): return a.isEmpty
        case .object(let o): return o.isEmpty
        default: return false
        }
    }
}

/// GET /api/notifications satırı (panel masked(store.Notification)). Gizli değerler "••••" olarak gelir.
/// Wire.decoder (convertFromSnakeCase) config sözlük anahtarlarını da çevirdiği için ayrı çözücüyle okunur.
struct NotificationChannel: Decodable, Equatable, Identifiable {
    struct Quiet: Codable, Equatable {
        var start: String
        var end: String
        var tz: String?
        /// critical | none
        var mode: String?
    }
    var id: Int
    var name: String
    var type: String
    var config: [String: JSONValue]
    var isDefault: Bool
    var active: Bool
    /// Boş: tüm türler (olay onayı hariç).
    var events: [String]
    var quiet: Quiet?
    var delayMin: Int
    var escalateMin: Int
    var lang: String
    var tagRules: Int

    enum CodingKeys: String, CodingKey {
        case id, name, type, config, active, events, lang
        case isDefault = "is_default", quiet = "quiet_hours", delayMin = "delay_min", escalateMin = "escalate_min"
        case tagRules = "tag_rules"
    }

    init(id: Int, name: String, type: String, config: [String: JSONValue], isDefault: Bool = false, active: Bool = true,
         events: [String] = [], quiet: Quiet? = nil, delayMin: Int = 0, escalateMin: Int = 0, lang: String = "", tagRules: Int = 0) {
        self.id = id; self.name = name; self.type = type; self.config = config; self.isDefault = isDefault
        self.active = active; self.events = events; self.quiet = quiet; self.delayMin = delayMin
        self.escalateMin = escalateMin; self.lang = lang; self.tagRules = tagRules
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: CodingKeys.self)
        id = try c.decode(Int.self, forKey: .id)
        name = try c.decode(String.self, forKey: .name)
        type = try c.decode(String.self, forKey: .type)
        config = (try? c.decodeIfPresent([String: JSONValue].self, forKey: .config)) ?? [:]
        isDefault = (try? c.decodeIfPresent(Bool.self, forKey: .isDefault)) ?? false
        active = (try? c.decodeIfPresent(Bool.self, forKey: .active)) ?? true
        events = (try? c.decodeIfPresent([String].self, forKey: .events)) ?? []
        quiet = try? c.decodeIfPresent(Quiet.self, forKey: .quiet)
        delayMin = (try? c.decodeIfPresent(Int.self, forKey: .delayMin)) ?? 0
        escalateMin = (try? c.decodeIfPresent(Int.self, forKey: .escalateMin)) ?? 0
        lang = (try? c.decodeIfPresent(String.self, forKey: .lang)) ?? ""
        tagRules = ((try? c.decodeIfPresent([JSONValue].self, forKey: .tagRules)) ?? []).count
    }

    /// Okunur ayar satırları: boş değerler atlanır, anahtar sırası sabit.
    struct ConfigRow: Identifiable, Equatable {
        var key: String
        var value: String
        var secret: Bool
        var id: String { key }
    }

    var configRows: [ConfigRow] {
        config.keys.sorted().compactMap { k in
            guard let v = config[k], !v.isEmpty else { return nil }
            let s = v.display
            return ConfigRow(key: k, value: s, secret: s.hasPrefix("••"))
        }
    }

    /// Olay süzgecinin grupları (web NOTIFY_EVENT_GROUPS ile aynı); boş liste: hepsi.
    static let eventGroups: [(id: String, kinds: [String])] = [
        ("down", ["down"]), ("up", ["up"]), ("reminder", ["reminder"]), ("cert", ["cert"]), ("domain", ["domain"]),
        ("slow", ["slow", "slow_resolved"]), ("location", ["location_down", "location_up"]),
        ("server", ["server_alert", "server_resolved", "server_reboot"]),
        ("probe", ["probe_offline", "probe_online", "mesh", "mesh_resolved", "probe_uplink_failover", "probe_uplink_restored"]),
        ("acked", ["acked"]),
    ]

    /// Kanalın aldığı grup kimlikleri; nil: tüm türler.
    var eventGroupIds: [String]? {
        guard !events.isEmpty else { return nil }
        let set = Set(events)
        return Self.eventGroups.filter { g in g.kinds.contains { set.contains($0) } }.map(\.id)
    }

    /// Tür adı (marka adları çevrilmez).
    static func typeName(_ t: String) -> String {
        switch t {
        case "email": return L("channel.type.email")
        case "webpush": return L("channel.type.webpush")
        case "ios": return "Bekci iOS"
        case "webhook": return "Webhook"
        case "telegram": return "Telegram"
        case "slack": return "Slack"
        case "discord": return "Discord"
        case "teams": return "Microsoft Teams"
        case "googlechat": return "Google Chat"
        case "whatsapp": return "WhatsApp"
        case "ntfy": return "ntfy"
        case "pagerduty": return "PagerDuty"
        case "opsgenie": return "Opsgenie"
        case "pushover": return "Pushover"
        case "pushbullet": return "Pushbullet"
        case "homeassistant": return "Home Assistant"
        case "rocketchat": return "Rocket.Chat"
        case "netgsm": return "NetGSM"
        case "line": return "LINE"
        default: return t.prefix(1).uppercased() + t.dropFirst()
        }
    }
}

/// POST /api/notifications/test gövdesi: kayıtlı kanalın kimliği ve maskeli config'i; panel gizli değerleri
/// kayıtlı kanaldan tamamlar (MergeSecrets), kanal config'i değişmez.
struct ChannelTestInput: Encodable {
    var id: Int
    var type: String
    var config: [String: JSONValue]
    var lang: String
}

/// Bildirim kanalları (MOBIL-TASARIM-2 3.1). Yönetim düzeyinde (features.mobile_manage, mobile_scope mobileManageRe).
/// Kanal ekleme ve gizli değer düzenleme panelde kalır (3.2).
protocol ChannelsAPI {
    func notificationChannels() async throws -> [NotificationChannel]
    func testChannel(_ c: NotificationChannel) async throws
    func setChannelActive(id: Int, active: Bool) async throws -> NotificationChannel
}

extension BekciClient: ChannelsAPI {
    func notificationChannels() async throws -> [NotificationChannel] {
        let data = try await request("GET", "/api/notifications")
        do { return try JSONDecoder().decode([NotificationChannel].self, from: data) } catch { throw BekciError.decoding }
    }

    func testChannel(_ c: NotificationChannel) async throws {
        _ = try await request("POST", "/api/notifications/test",
                              body: ChannelTestInput(id: c.id, type: c.type, config: c.config, lang: c.lang))
    }

    func setChannelActive(id: Int, active: Bool) async throws -> NotificationChannel {
        let data = try await request("PUT", "/api/notifications/\(id)/active", body: ["active": active])
        do { return try JSONDecoder().decode(NotificationChannel.self, from: data) } catch { throw BekciError.decoding }
    }
}

// MARK: Örnek panel

extension DemoAPI: ChannelsAPI {
    /// Daha fazla satırındaki 7 kanal ile aynı kimlik ve adlar (DemoAPI.demoChannelNames).
    func notificationChannels() async throws -> [NotificationChannel] {
        let mask = JSONValue.string("••••••")
        let base: [NotificationChannel] = [
            NotificationChannel(id: 1, name: "E-posta: ekip", type: "email",
                                config: ["host": .string("smtp.kadir.app"), "port": .int(587), "security": .string("starttls"),
                                         "username": .string("bekci@kadir.app"), "password": mask,
                                         "from": .string("bekci@kadir.app"), "to": .array([.string("ekip@kadir.app")])],
                                isDefault: true, delayMin: 2),
            NotificationChannel(id: 2, name: "ntfy telefon", type: "ntfy",
                                config: ["url": .string("https://ntfy.kadir.app"), "topic": .string("bekci"), "token": mask,
                                         "priority": .int(4)]),
            NotificationChannel(id: 3, name: "Telegram nöbet", type: "telegram",
                                config: ["bot_token": mask, "chat_id": .string("-100184422")],
                                events: ["down", "up", "server_alert", "server_resolved", "server_reboot"],
                                quiet: .init(start: "23:00", end: "07:00", tz: "Europe/Istanbul", mode: "critical"),
                                escalateMin: 30),
            NotificationChannel(id: 4, name: "Tarayıcı", type: "webpush", config: [:]),
            NotificationChannel(id: 5, name: "Slack #ops", type: "slack", config: ["webhook_url": mask, "channel": .string("#ops")],
                                tagRules: 2),
            NotificationChannel(id: 6, name: "Webhook: olay kaydı", type: "webhook",
                                config: ["url": .string("https://hooks.kadir.app/bekci"), "method": .string("POST"), "secret": mask],
                                events: ["down", "up", "acked"], lang: "en"),
            NotificationChannel(id: 7, name: "E-posta: müşteri", type: "email",
                                config: ["host": .string("smtp.kadir.app"), "port": .int(587), "password": mask,
                                         "to": .array([.string("destek@musteri.com")])],
                                active: false),
        ]
        return base.map { c in var c = c; c.active = demoChannelActive[c.id] ?? c.active; return c }
    }

    func testChannel(_ c: NotificationChannel) async throws {
        try await Task.sleep(nanoseconds: 600_000_000)
    }

    func setChannelActive(id: Int, active: Bool) async throws -> NotificationChannel {
        demoChannelActive[id] = active
        guard let c = try await notificationChannels().first(where: { $0.id == id }) else { throw BekciError.server("404") }
        return c
    }
}
