import Foundation

// Nöbet çizelgesi (Pro, ÜRÜN-11j): ana ekranda şu anki nöbetçi + Devral 1/4/8 sa.
// Uçlar Pro'da; lisans yoksa 402, eski panel 404, müşteri kapsamlı kullanıcıya boş liste.
// Devral mobil müdahale düzeyinde, Face ID istemez (panel RegisterMobileRoute).

/// GET /api/pro/nobet/simdi satırı.
struct OnCallRow: Decodable, Equatable, Identifiable {
    struct Now: Decodable, Equatable {
        var userId: Int?
        var gap: Bool?
        var override: Bool?
        var until: Int?
    }
    var id: Int
    var name: String
    var userName: String?
    /// İsteyen kullanıcı şu an bu çizelgede nöbetçi.
    var me: Bool?
    var now: Now

    var isGap: Bool { now.gap == true }
    var isMe: Bool { me == true }
}

protocol OnCallAPI {
    func onCallNow() async throws -> [OnCallRow]
    /// Kendi adına şimdiden `hours` saat devralma.
    func takeOver(scheduleId: Int, hours: Int) async throws
}

private struct TakeOverBody: Encodable { var hours: Int }

extension BekciClient: OnCallAPI {
    func onCallNow() async throws -> [OnCallRow] { try await get("/api/pro/nobet/simdi") }

    func takeOver(scheduleId: Int, hours: Int) async throws {
        _ = try await request("POST", "/api/pro/nobet/cizelgeler/\(scheduleId)/devralma", body: TakeOverBody(hours: hours))
    }
}

// MARK: Örnek panel

/// Örnek panelde devralma bellekte tutulur (çizelge kimliği -> bitiş).
private var demoTakeOver: [Int: Int] = [:]

extension DemoAPI: OnCallAPI {
    func onCallNow() async throws -> [OnCallRow] {
        let n = DemoAPI.defaultNow
        if let until = demoTakeOver[1], until > n {
            return [OnCallRow(id: 1, name: L("oncall.demoSchedule"), userName: L("oncall.demoYou"), me: true,
                              now: .init(userId: 99, gap: false, override: true, until: until))]
        }
        return [OnCallRow(id: 1, name: L("oncall.demoSchedule"), userName: "Selin Kaya", me: false,
                          now: .init(userId: 2, gap: false, override: false, until: DemoAPI.at(n, day: 1, 9, 0)))]
    }

    func takeOver(scheduleId: Int, hours: Int) async throws {
        demoTakeOver[scheduleId] = DemoAPI.defaultNow + hours * 3600
    }
}
