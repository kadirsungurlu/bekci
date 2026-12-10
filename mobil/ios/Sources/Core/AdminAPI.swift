import Foundation

// Yönetici ekranları (542, MOBIL-TASARIM-2 3.1): Kullanıcılar, İşlem kaydı, Ayarlar, Lisans.
// Uçlar panelde yönetim düzeyinde (mobile_scope mobileManageRe) ve admin rolünde; PUT kullanıcı ve
// 2FA sıfırlama imzalıdır (X-Bekci-Onay). Kullanıcı ekleme, silme ve parola panelde kalır (3.2).

/// GET /api/users satırı (panel store.User). Kısıt alanları PUT'ta aynen geri gönderilir.
struct UserRow: Decodable, Equatable, Identifiable {
    struct TagRule: Codable, Equatable {
        var tagId: Int
        var value: String
        enum CodingKeys: String, CodingKey { case tagId = "tag_id", value }
        init(tagId: Int, value: String) { self.tagId = tagId; self.value = value }
        /// Wire.decoder snake_case'i çevirir (tag_id -> tagId); kodlama tag_id ile.
        private enum DKeys: String, CodingKey { case tagId, value }
        init(from d: Decoder) throws {
            let c = try d.container(keyedBy: DKeys.self)
            tagId = (try? c.decode(Int.self, forKey: .tagId)) ?? 0
            value = (try? c.decode(String.self, forKey: .value)) ?? ""
        }
    }
    var id: Int
    var username: String
    var displayName: String?
    var role: String
    var disabled: Bool
    var allMonitors: Bool?
    var monitorIds: [Int]?
    var pickedMonitorIds: [Int]?
    var serverIds: [Int]?
    var tagRules: [TagRule]?
    var lastLoginAt: Int?
    var twoFactorEnabled: Bool?
    var oidc: Bool?

    var shownName: String { (displayName?.isEmpty == false ? displayName! : username) }
}

/// PUT /api/users/{id} gövdesi (panel userInput). e-posta gönderilmez: panel değiştirmez.
struct UserUpdate: Encodable, Equatable {
    var username: String
    var displayName: String
    var role: String
    var disabled: Bool
    var allMonitors: Bool
    var monitorIds: [Int]
    var serverIds: [Int]
    var tagRules: [UserRow.TagRule]

    enum CodingKeys: String, CodingKey {
        case username, displayName = "display_name", role, disabled, allMonitors = "all_monitors",
             monitorIds = "monitor_ids", serverIds = "server_ids", tagRules = "tag_rules"
    }

    /// Var olan kullanıcının kısıtlarını koruyarak rol/durum değişikliği (web UserForm ile aynı kural).
    init(_ u: UserRow, role: String, disabled: Bool) {
        username = u.username
        displayName = u.displayName ?? ""
        self.role = role
        self.disabled = disabled
        allMonitors = u.allMonitors ?? true
        monitorIds = allMonitors ? [] : (u.pickedMonitorIds ?? u.monitorIds ?? [])
        serverIds = u.serverIds ?? []
        tagRules = u.tagRules ?? []
    }
}

/// GET /api/audit satırı (panel store.AuditEntry; detail yanıt dilinde).
struct AuditRow: Decodable, Equatable, Identifiable {
    var id: Int
    var time: Int
    var username: String
    var action: String
    var targetType: String?
    var targetName: String?
    var detail: String?
    var ip: String?

    /// Ayrıntı parçaları: "Mobil cihaz: <ad>" / "Mobile device: <ad>" ve "Face ID ile onaylandı" ayrı gösterilir.
    struct Parts: Equatable {
        var text: String
        var device: String?
        var apiKey: String?
        var faceID: Bool
    }

    var parts: Parts {
        var rest: [String] = []
        var p = Parts(text: "", device: nil, apiKey: nil, faceID: false)
        for raw in (detail ?? "").components(separatedBy: "; ") {
            let s = raw.trimmingCharacters(in: .whitespaces)
            if s.isEmpty { continue }
            if let d = Self.cut(s, ["Mobil cihaz: ", "Mobile device: "]) { p.device = d; continue }
            if let k = Self.cut(s, ["API anahtarı: ", "API key: "]) { p.apiKey = k; continue }
            if s == "Face ID ile onaylandı" || s == "Confirmed with Face ID" { p.faceID = true; continue }
            rest.append(s)
        }
        p.text = rest.joined(separator: "; ")
        return p
    }

    private static func cut(_ s: String, _ prefixes: [String]) -> String? {
        for pre in prefixes where s.hasPrefix(pre) { return String(s.dropFirst(pre.count)) }
        return nil
    }
}

struct AuditFacets: Decodable, Equatable {
    var users: [String]?
    var actions: [String]?
}

/// GET /api/settings özeti (panel AppSettings). Yalnız okunur; bilinmeyen alanlar yok sayılır.
struct PanelSettings: Decodable, Equatable {
    var retentionRawDays: Int?
    var retentionHourlyDays: Int?
    var retentionIncidentDays: Int?
    var retentionCaptureDays: Int?
    var retentionAuditDays: Int?
    var certDays: [Int]?
    var domainDays: [Int]?
    var backupKeep: Int?
    var notifyLang: String?
    var systemMailChannelId: Int?
    var agentAutoUpdate: Bool?
    var updateCheck: Bool?
    var mobileManage: Bool?
    var localLocationName: String?
    var meshEnabled: Bool?
}

/// GET /api/license ve /api/license/detail (panel licenseState + licenseDetail).
struct LicenseInfo: Decodable, Equatable {
    var proDerleme: Bool?
    var etkin: Bool
    var kaynak: String?
    var neden: String?
    var ozellikler: [String]?
    var tur: String?
    var bitis: String?
    var kalanGun: Int?
    var uyari: String?
    // yalnız detail
    var musteri: String?
    var kiraBitis: String?
    var denemeBitis: String?
    var panelId: String?
    var lisansKimlik: String?
    var cevrimdisi: Bool?
    var sonBasari: String?
    var sonHata: String?
}

protocol AdminAPI {
    func users() async throws -> [UserRow]
    func updateUser(id: Int, _ u: UserUpdate, signer: ConfirmSigner?) async throws
    func resetTwoFactor(id: Int, signer: ConfirmSigner?) async throws
    /// before: son görülen kaydın kimliği (daha eskiler); 0 ilk sayfa.
    func audit(user: String?, action: String?, before: Int, limit: Int) async throws -> [AuditRow]
    func auditFacets() async throws -> AuditFacets
    func panelSettings() async throws -> PanelSettings
    func license() async throws -> LicenseInfo
    func licenseDetail() async throws -> LicenseInfo
}

extension BekciClient: AdminAPI {
    func users() async throws -> [UserRow] { try await get("/api/users") }

    func updateUser(id: Int, _ u: UserUpdate, signer: ConfirmSigner?) async throws {
        _ = try await request("PUT", "/api/users/\(id)", body: u, signer: signer)
    }

    func resetTwoFactor(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("POST", "/api/users/\(id)/2fa/reset", signer: signer)
    }

    func audit(user: String?, action: String?, before: Int, limit: Int) async throws -> [AuditRow] {
        var c = URLComponents()
        c.path = "/api/audit"
        var q = [URLQueryItem(name: "limit", value: "\(limit)")]
        if before > 0 { q.append(URLQueryItem(name: "before", value: "\(before)")) }
        if let user, !user.isEmpty { q.append(URLQueryItem(name: "user", value: user)) }
        if let action, !action.isEmpty { q.append(URLQueryItem(name: "action", value: action)) }
        c.queryItems = q
        return try await get(c.string ?? "/api/audit")
    }

    func auditFacets() async throws -> AuditFacets { try await get("/api/audit/facets") }
    func panelSettings() async throws -> PanelSettings { try await get("/api/settings") }
    func license() async throws -> LicenseInfo { try await get("/api/license") }
    func licenseDetail() async throws -> LicenseInfo { try await get("/api/license/detail") }
}

// MARK: Örnek panel

extension DemoAPI: AdminAPI {
    private func demoUserList() -> [UserRow] {
        if let u = demoUsers { return u }
        let n = Int(Date().timeIntervalSince1970)
        let u = [
            UserRow(id: 1, username: "kadir", displayName: "Kadir", role: "admin", disabled: false, allMonitors: true,
                    lastLoginAt: n - 420, twoFactorEnabled: true),
            UserRow(id: 2, username: "demo", displayName: "Örnek yönetici", role: "admin", disabled: false, allMonitors: true,
                    lastLoginAt: n - 60, twoFactorEnabled: false),
            UserRow(id: 3, username: "nobetci", displayName: "Nöbetçi ekip", role: "editor", disabled: false, allMonitors: true,
                    lastLoginAt: n - 3 * 3600, twoFactorEnabled: true),
            UserRow(id: 4, username: "musteri", displayName: "Serversystem müşteri", role: "viewer", disabled: false,
                    allMonitors: false, pickedMonitorIds: [1, 2], serverIds: [], lastLoginAt: n - 6 * 86400, twoFactorEnabled: false),
            UserRow(id: 5, username: "stajyer", displayName: "Eski stajyer", role: "viewer", disabled: true, allMonitors: true,
                    lastLoginAt: n - 94 * 86400, twoFactorEnabled: false),
        ]
        demoUsers = u
        return u
    }

    private func demoAuditList() -> [AuditRow] {
        if let a = demoAuditRows { return a }
        let n = Int(Date().timeIntervalSince1970)
        let tr = Locale.current.language.languageCode?.identifier != "en"
        let dev = tr ? "Mobil cihaz: iPhone 15 Pro" : "Mobile device: iPhone 15 Pro"
        let face = tr ? "Face ID ile onaylandı" : "Confirmed with Face ID"
        let a = [
            AuditRow(id: 120, time: n - 1840, username: "kadir", action: "user.update", targetType: "user",
                     targetName: "nobetci", detail: (tr ? "rol: editor; " : "role: editor; ") + dev + "; " + face, ip: "31.223.51.194"),
            AuditRow(id: 119, time: n - 2 * 3600, username: "kadir", action: "monitor.pause", targetType: "monitor",
                     targetName: "panel.kadir.app", detail: dev, ip: "31.223.51.194"),
            AuditRow(id: 118, time: n - 5 * 3600, username: "nobetci", action: "incident.ack", targetType: "incident",
                     targetName: "bekci.app", detail: "", ip: "78.186.136.228"),
            AuditRow(id: 117, time: n - 26 * 3600, username: "kadir", action: "monitor.delete", targetType: "monitor",
                     targetName: "eski-api.kadir.app", detail: dev + "; " + face, ip: "31.223.51.194"),
            AuditRow(id: 116, time: n - 30 * 3600, username: "kadir", action: "settings.update", targetType: "settings",
                     targetName: "", detail: "", ip: "78.186.136.228"),
            AuditRow(id: 115, time: n - 50 * 3600, username: "kadir", action: "login.success", targetType: "user",
                     targetName: "kadir", detail: "", ip: "78.186.136.228"),
        ]
        demoAuditRows = a
        return a
    }

    func users() async throws -> [UserRow] { demoUserList() }

    func updateUser(id: Int, _ u: UserUpdate, signer: ConfirmSigner?) async throws {
        var list = demoUserList()
        guard let i = list.firstIndex(where: { $0.id == id }) else { throw BekciError.notFound }
        list[i].role = u.role
        list[i].disabled = u.disabled
        demoUsers = list
        let tr = Locale.current.language.languageCode?.identifier != "en"
        var rows = demoAuditList()
        let detail = (tr ? "rol: " : "role: ") + u.role + (u.disabled ? (tr ? ", devre dışı" : ", disabled") : "")
            + (tr ? "; Mobil cihaz: iPhone; Face ID ile onaylandı" : "; Mobile device: iPhone; Confirmed with Face ID")
        rows.insert(AuditRow(id: (rows.first?.id ?? 0) + 1, time: Int(Date().timeIntervalSince1970), username: "demo",
                             action: "user.update", targetType: "user", targetName: u.username, detail: detail, ip: ""), at: 0)
        demoAuditRows = rows
    }

    func resetTwoFactor(id: Int, signer: ConfirmSigner?) async throws {
        var list = demoUserList()
        if let i = list.firstIndex(where: { $0.id == id }) { list[i].twoFactorEnabled = false }
        demoUsers = list
    }

    func audit(user: String?, action: String?, before: Int, limit: Int) async throws -> [AuditRow] {
        demoAuditList().filter { r in
            (before == 0 || r.id < before) && (user == nil || user == "" || r.username == user)
                && (action == nil || action == "" || r.action == action)
        }.prefix(limit).map { $0 }
    }

    func auditFacets() async throws -> AuditFacets {
        let rows = demoAuditList()
        return AuditFacets(users: Array(Set(rows.map(\.username))).sorted(), actions: Array(Set(rows.map(\.action))).sorted())
    }

    func panelSettings() async throws -> PanelSettings {
        PanelSettings(retentionRawDays: 30, retentionHourlyDays: 365, retentionIncidentDays: 0, retentionCaptureDays: 30,
                      retentionAuditDays: 365, certDays: [21, 14, 7, 3, 1], domainDays: [30, 14, 7], backupKeep: 7,
                      notifyLang: "tr", systemMailChannelId: 3, agentAutoUpdate: true, updateCheck: true, mobileManage: true,
                      localLocationName: L("demo.loc.ist"), meshEnabled: true)
    }

    func license() async throws -> LicenseInfo { try await licenseDetail() }

    func licenseDetail() async throws -> LicenseInfo {
        let end = Date().addingTimeInterval(214 * 86400).ISO8601Format()
        return LicenseInfo(proDerleme: true, etkin: true, kaynak: "anahtar", ozellikler: ["topoloji", "betik", "hosting_denetim"],
                           tur: "omur_cevrimdisi", bitis: end, kalanGun: 214, musteri: "Kadir",
                           panelId: "6f1c2a9e-4b7d-4e21-9a3f-0c8d5e7b1a42", lisansKimlik: "BK-2026-0042", cevrimdisi: true)
    }
}
