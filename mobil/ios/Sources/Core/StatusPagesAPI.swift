import Foundation

/// GET /api/status-pages satırı (panel pageListItem: StatusPage + summary). Yalnız uygulamanın kullandığı alanlar.
struct StatusPageRow: Decodable, Equatable, Identifiable {
    struct Summary: Decodable, Equatable {
        /// up | partial | down | unknown (herkese açık sayfadaki kural)
        var status: String?
        var monitors: Int?
        var down: Int?
        var ongoing: Int?
    }
    struct Section: Decodable, Equatable {
        var monitors: [Int]?
    }
    var id: Int
    var title: String
    var slug: String
    var customDomain: String?
    var published: Bool?
    var hasPassword: Bool?
    var sections: [Section]?
    var summary: Summary?

    var monitorCount: Int { summary?.monitors ?? (sections ?? []).reduce(0) { $0 + ($1.monitors?.count ?? 0) } }

    /// Herkese açık adres: özel alan adı varsa o, yoksa panel adresi + /durum/{slug} (web Durum sayfaları ile aynı).
    func publicURL(panel address: String) -> URL? {
        if let d = customDomain, !d.isEmpty { return URL(string: "https://\(d)") }
        guard var c = URLComponents(string: address), c.scheme != nil else { return nil }
        c.path = "/durum/\(slug)"
        return c.url
    }

    /// Satırda gösterilen kısa adres (şema yok).
    func displayAddress(panel address: String) -> String {
        if let d = customDomain, !d.isEmpty { return d }
        let host = URLComponents(string: address)?.host ?? address
        return "\(host)/durum/\(slug)"
    }
}

/// Durum sayfası duyurusu (panel store.Announcement).
struct Announcement: Decodable, Equatable, Identifiable {
    var id: Int
    var pageId: Int
    var title: String
    var body: String
    /// info | warning | danger | success
    var severity: String
    var startsAt: Int
    /// 0: süresiz
    var endsAt: Int

    static let severities = ["info", "warning", "danger", "success"]

    /// live | scheduled | ended (web Duyurular ile aynı kural)
    func phase(now: Int) -> String {
        if endsAt > 0 && endsAt <= now { return "ended" }
        if startsAt > now { return "scheduled" }
        return "live"
    }
}

/// POST /api/status-pages/{id}/announcements ve PUT /api/announcements/{id} gövdesi (panel announcementInput).
/// starts_at 0: hemen; ends_at 0: süresiz.
struct AnnouncementInput: Encodable, Equatable {
    var title: String
    var body: String
    var severity: String
    var startsAt: Int
    var endsAt: Int

    enum CodingKeys: String, CodingKey {
        case title, body, severity, startsAt = "starts_at", endsAt = "ends_at"
    }
}

/// Durum sayfaları ve duyurular. Tümü yönetim düzeyinde (features.mobile_manage, mobile_scope mobileManageRe);
/// silme imzalıdır (X-Bekci-Onay). Sayfa tasarımı (yerleşim, logo, tema, alan adı) panelde kalır.
protocol StatusPagesAPI {
    func statusPageRows() async throws -> [StatusPageRow]
    func announcements(pageId: Int) async throws -> [Announcement]
    func createAnnouncement(pageId: Int, _ a: AnnouncementInput) async throws
    func updateAnnouncement(id: Int, _ a: AnnouncementInput) async throws
    func deleteAnnouncement(id: Int, signer: ConfirmSigner?) async throws
}

extension BekciClient: StatusPagesAPI {
    func statusPageRows() async throws -> [StatusPageRow] { try await get("/api/status-pages") }

    func announcements(pageId: Int) async throws -> [Announcement] {
        try await get("/api/status-pages/\(pageId)/announcements")
    }

    func createAnnouncement(pageId: Int, _ a: AnnouncementInput) async throws {
        _ = try await request("POST", "/api/status-pages/\(pageId)/announcements", body: a)
    }

    func updateAnnouncement(id: Int, _ a: AnnouncementInput) async throws {
        _ = try await request("PUT", "/api/announcements/\(id)", body: a)
    }

    func deleteAnnouncement(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/announcements/\(id)", signer: signer)
    }
}

// MARK: Örnek panel

extension DemoAPI: StatusPagesAPI {
    /// Daha fazla satırındaki "3 sayfa" ile aynı: biri kısmi sorunlu, biri özel alan adlı.
    func statusPageRows() async throws -> [StatusPageRow] {
        [
            StatusPageRow(id: 1, title: "Kadir durum", slug: "kadir", customDomain: "durum.kadir.app", published: true,
                          summary: .init(status: "partial", monitors: 8, down: 1, ongoing: 1)),
            StatusPageRow(id: 2, title: "Serversystem müşteri durumu", slug: "musteri", published: true,
                          summary: .init(status: "up", monitors: 5, down: 0, ongoing: 0)),
            StatusPageRow(id: 3, title: "Bekci durum", slug: "bekci", published: false,
                          summary: .init(status: "up", monitors: 3, down: 0, ongoing: 0)),
        ]
    }

    private func demoAnnouncements() -> [Int: [Announcement]] {
        if let a = demoAnn { return a }
        let n = Int(Date().timeIntervalSince1970)
        let a: [Int: [Announcement]] = [
            1: [
                Announcement(id: 11, pageId: 1, title: "Planlı veritabanı bakımı",
                             body: "Bu gece 23:00-00:00 arası panel birkaç dakika yanıt vermeyebilir.",
                             severity: "warning", startsAt: n - 3600, endsAt: n + 5 * 3600),
                Announcement(id: 12, pageId: 1, title: "DNS sağlayıcısı değişiyor",
                             body: "Alan adı kayıtları yeni sağlayıcıya taşınıyor; kesinti beklenmiyor.",
                             severity: "info", startsAt: n + 9 * 3600, endsAt: n + 11 * 3600),
                Announcement(id: 13, pageId: 1, title: "E-posta gecikmesi giderildi",
                             body: "Bildirim e-postaları yeniden zamanında gidiyor.",
                             severity: "success", startsAt: n - 3 * 86400, endsAt: n - 2 * 86400),
            ],
        ]
        demoAnn = a
        return a
    }

    func announcements(pageId: Int) async throws -> [Announcement] { demoAnnouncements()[pageId] ?? [] }

    func createAnnouncement(pageId: Int, _ a: AnnouncementInput) async throws {
        var all = demoAnnouncements()
        let id = (all.values.flatMap { $0 }.map(\.id).max() ?? 10) + 1
        let n = Int(Date().timeIntervalSince1970)
        all[pageId, default: []].append(Announcement(id: id, pageId: pageId, title: a.title, body: a.body, severity: a.severity,
                                                     startsAt: a.startsAt > 0 ? a.startsAt : n, endsAt: a.endsAt))
        demoAnn = all
    }

    func updateAnnouncement(id: Int, _ a: AnnouncementInput) async throws {
        var all = demoAnnouncements()
        for (p, list) in all {
            if let i = list.firstIndex(where: { $0.id == id }) {
                all[p]?[i].title = a.title; all[p]?[i].body = a.body; all[p]?[i].severity = a.severity
                all[p]?[i].startsAt = a.startsAt > 0 ? a.startsAt : list[i].startsAt
                all[p]?[i].endsAt = a.endsAt
            }
        }
        demoAnn = all
    }

    func deleteAnnouncement(id: Int, signer: ConfirmSigner?) async throws {
        var all = demoAnnouncements()
        for p in all.keys { all[p]?.removeAll { $0.id == id } }
        demoAnn = all
    }
}
