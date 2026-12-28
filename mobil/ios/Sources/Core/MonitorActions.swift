import Foundation

/// İzleyici eylemleri (MOBIL-TASARIM-2 3.1, 4.2): duraklat/sürdür müdahale düzeyinde; kopyala, sil, toplu,
/// kanal ve etiket ataması yönetim düzeyinde. Sil imzalıdır (X-Bekci-Onay). Widget hedefine girmez.
protocol MonitorActionsAPI {
    func pauseMonitor(id: Int) async throws
    func resumeMonitor(id: Int) async throws
    /// POST /api/monitors/{id}/clone: yeni izleyicinin kimliği.
    func cloneMonitor(id: Int) async throws -> Int
    func deleteMonitor(id: Int, signer: ConfirmSigner?) async throws
    /// POST /api/monitors/bulk: action pause | resume | add_tag (toplu silme mobilde yok).
    func bulkMonitors(ids: [Int], action: String, tagId: Int?) async throws
    /// PUT /api/monitors/{id}/notifications: listeyi tamamen değiştirir.
    func setMonitorChannels(id: Int, ids: [Int]) async throws
    /// Silme onayı için: 90 günlük günlük kovalar, olay sayısı, izleyiciyi içeren durum sayfası sayısı.
    func deleteSummary(id: Int, tagIds: [Int]) async -> MonitorDeleteSummary
    /// POST /api/mobile/maintenance yalnız bu izleyiciler için.
    func monitorMaintenance(ids: [Int], minutes: Int, title: String) async throws
}

struct MonitorDeleteSummary: Equatable {
    var days: [Int]? = nil
    var incidents = 0
    var pages = 0

    /// Günlük kova -> şerit değeri: 0 sorunsuz, 1 kısa kesinti, 2 kesinti (başarısız oran %5 ve üstü).
    static func strip(_ pts: [HourBucket], now: Int, count: Int = 90) -> [Int] {
        var out = Array(repeating: 0, count: count)
        let day = 86_400
        let start = now - count * day
        for p in pts where p.down > 0 {
            let i = (p.t - start) / day
            guard i >= 0, i < count else { continue }
            let total = p.up + p.down
            out[i] = max(out[i], p.down * 20 >= total ? 2 : 1)
        }
        return out
    }
}

private struct BulkBody: Encodable {
    var ids: [Int]
    var action: String
    var tagId: Int?
    enum CodingKeys: String, CodingKey { case ids, action, tagId = "tag_id" }
}

private struct ChannelsBody: Encodable {
    var ids: [Int]
    enum CodingKeys: String, CodingKey { case ids = "notification_ids" }
}

private struct QuickMaintBody: Encodable {
    var title: String
    var minutes: Int
    var monitorIds: [Int]
    enum CodingKeys: String, CodingKey { case title, minutes, monitorIds = "monitor_ids" }
}

extension BekciClient: MonitorActionsAPI {
    func pauseMonitor(id: Int) async throws { _ = try await request("POST", "/api/monitors/\(id)/pause", body: EmptyBody()) }

    func resumeMonitor(id: Int) async throws { _ = try await request("POST", "/api/monitors/\(id)/resume", body: EmptyBody()) }

    func cloneMonitor(id: Int) async throws -> Int {
        let data = try await request("POST", "/api/monitors/\(id)/clone", body: EmptyBody())
        guard let root = try? JSONSerialization.jsonObject(with: data) as? [String: Any] else { throw BekciError.decoding }
        let m = (root["monitor"] as? [String: Any]) ?? root
        guard let nid = (m["id"] as? NSNumber)?.intValue else { throw BekciError.decoding }
        return nid
    }

    func deleteMonitor(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/monitors/\(id)", signer: signer)
    }

    func bulkMonitors(ids: [Int], action: String, tagId: Int?) async throws {
        _ = try await request("POST", "/api/monitors/bulk", body: BulkBody(ids: ids, action: action, tagId: tagId))
    }

    func setMonitorChannels(id: Int, ids: [Int]) async throws {
        _ = try await request("PUT", "/api/monitors/\(id)/notifications", body: ChannelsBody(ids: ids))
    }

    func deleteSummary(id: Int, tagIds: [Int]) async -> MonitorDeleteSummary {
        let s = Parallel { try await self.seriesHourly(monitorId: id, range: "90d") }
        let i = Parallel { try await self.monitorIncidents(monitorId: id) }
        let p = Parallel { try await self.request("GET", "/api/status-pages") }
        var out = MonitorDeleteSummary()
        if let pts = (try? await s.value)?.points { out.days = MonitorDeleteSummary.strip(pts, now: Int(Date().timeIntervalSince1970)) }
        out.incidents = (try? await i.value)?.count ?? 0
        if let data = try? await p.value, let pages = try? JSONSerialization.jsonObject(with: data) as? [[String: Any]] {
            out.pages = pages.filter { page in
                ((page["sections"] as? [[String: Any]]) ?? []).contains { sec in
                    if let t = (sec["tag_id"] as? NSNumber)?.intValue, t > 0, tagIds.contains(t) { return true }
                    return ((sec["monitors"] as? [[String: Any]]) ?? []).contains { ($0["id"] as? NSNumber)?.intValue == id }
                }
            }.count
        }
        return out
    }

    func monitorMaintenance(ids: [Int], minutes: Int, title: String) async throws {
        _ = try await request("POST", "/api/mobile/maintenance", body: QuickMaintBody(title: title, minutes: minutes, monitorIds: ids))
    }
}

extension DemoAPI: MonitorActionsAPI {
    func pauseMonitor(id: Int) async throws {}
    func resumeMonitor(id: Int) async throws {}

    func cloneMonitor(id: Int) async throws -> Int {
        var d = try await monitorEdit(id: id)
        nextMonitorId += 1
        d.id = nextMonitorId
        d.name = L("mact.cloneName", d.name)
        formStore[d.id] = d
        return d.id
    }

    func deleteMonitor(id: Int, signer: ConfirmSigner?) async throws {}
    func bulkMonitors(ids: [Int], action: String, tagId: Int?) async throws {}

    func setMonitorChannels(id: Int, ids: [Int]) async throws {
        if formStore[id] == nil { formStore[id] = try await monitorEdit(id: id) }
        formStore[id]?.notificationIds = ids
    }

    func deleteSummary(id: Int, tagIds: [Int]) async -> MonitorDeleteSummary {
        let days = (0..<90).map { i in i == 31 || i == 77 ? 2 : (i == 12 || i == 58 ? 1 : 0) }
        return MonitorDeleteSummary(days: days, incidents: 14, pages: 2)
    }

    func monitorMaintenance(ids: [Int], minutes: Int, title: String) async throws {}
}
