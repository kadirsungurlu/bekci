import Foundation

// Kontrol noktaları ve etiketler (541, MOBIL-TASARIM-2 3.1). Uçlar panelde yönetim düzeyinde
// (mobile_scope mobileManageRe): kontrol noktaları ve matris admin, etiket yazma editor rolü.
// "Tümünü güncelle" ve etiket silme imzalıdır (X-Bekci-Onay). Nokta ekleme ve belirteç panelde kalır (3.2).

/// GET /api/probes satırı (yöneticide panel probeAdminView). Bilinmeyen alanlar yok sayılır.
struct ProbeRow: Decodable, Equatable, Identifiable {
    struct Update: Decodable, Equatable {
        /// current | outdated | updating | failed | unsupported | unsigned | unversioned | newer | off | readonly | unknown
        var state: String
        var panel: String?
        var note: String?
        var requested: Bool?
    }
    var id: Int
    var name: String
    var active: Bool
    var online: Bool
    var lastSeenAt: Int?
    var version: String?
    var region: String?
    var code: String?
    var lastIp: String?
    var monitorCount: Int?
    var update: Update?

    /// Panel güncelleme sunabilir mi (agentupdate.go updateRefusal ile aynı kural).
    var canUpdate: Bool { ["outdated", "failed", "updating"].contains(update?.state ?? "") }
    var outdated: Bool { canUpdate }
    var regionText: String? {
        let r = [code, region].compactMap { $0?.isEmpty == false ? $0 : nil }
        return r.isEmpty ? nil : r.joined(separator: " ")
    }
}

/// GET /api/mesh yanıtı (panel meshViewResp). active=false: mesh kapalı ya da kalp atışı gönderen nokta 2'den az.
struct MeshMatrix: Decodable, Equatable {
    struct Node: Decodable, Equatable { var id: Int; var name: String }
    /// Yönlü bağlantı; state up | down | unknown. rtt yalnız kontrol noktaları arası ölçümde.
    struct Link: Decodable, Equatable {
        var src: Int
        var dst: Int
        var state: String
        var rttMs: Int?
        var lastOkAt: Int?
    }
    var active: Bool
    var nodes: [Node]
    var links: [Link]

    /// Bir noktanın her eşle iki yönlü bağlantısı (giden, gelen).
    struct Peer: Equatable, Identifiable {
        var id: Int
        var name: String
        var out: Link?
        var inn: Link?
        var tone: Tone {
            let o = out?.state, i = inn?.state
            if o == "up" && i == "up" { return .ok }
            if o == "down" && i == "down" { return .down }
            if o == "down" || i == "down" { return .degraded }
            return .idle
        }
    }

    func peers(of id: Int) -> [Peer] {
        nodes.filter { $0.id != id }.compactMap { n in
            let o = links.first { $0.src == id && $0.dst == n.id }
            let i = links.first { $0.src == n.id && $0.dst == id }
            if o == nil && i == nil { return nil }
            return Peer(id: n.id, name: n.id == 0 ? L("probes.main") : n.name, out: o, inn: i)
        }
    }
}

/// GET /api/tags satırı (panel tagView).
struct TagRow: Decodable, Equatable, Identifiable {
    var id: Int
    var name: String
    var color: String
    var monitorCount: Int?
}

/// Panelin sabit etiket paleti (web/src/lib/tags.ts TAG_COLORS ile aynı sıra).
enum TagPalette {
    static let colors = ["#64748b", "#ef4444", "#f97316", "#f59e0b", "#eab308", "#84cc16", "#22c55e", "#14b8a6",
                         "#06b6d4", "#0ea5e9", "#2563eb", "#ec4899", "#a16207", "#1e293b", "#e2e8f0"]
    static let defaultColor = "#64748b"
}

protocol ProbesTagsAPI {
    func probes() async throws -> [ProbeRow]
    func mesh() async throws -> MeshMatrix
    func updateProbe(id: Int) async throws -> ProbeRow
    /// İmzalı; güncelleme istenen ajan sayısını döner.
    func updateAllProbes(signer: ConfirmSigner?) async throws -> Int
    func tags() async throws -> [TagRow]
    func saveTag(id: Int?, name: String, color: String) async throws -> TagRow
    /// İmzalı.
    func deleteTag(id: Int, signer: ConfirmSigner?) async throws
}

private struct TagInput: Encodable { var name: String; var color: String }

extension BekciClient: ProbesTagsAPI {
    func probes() async throws -> [ProbeRow] { try await get("/api/probes") }
    func mesh() async throws -> MeshMatrix { try await get("/api/mesh") }

    func updateProbe(id: Int) async throws -> ProbeRow {
        let data = try await request("POST", "/api/probes/\(id)/update")
        do { return try Wire.decoder.decode(ProbeRow.self, from: data) } catch { throw BekciError.decoding }
    }

    func updateAllProbes(signer: ConfirmSigner?) async throws -> Int {
        struct R: Decodable { var requested: Int }
        let data = try await request("POST", "/api/probes/update-all?kind=location", signer: signer)
        return (try? Wire.decoder.decode(R.self, from: data))?.requested ?? 0
    }

    func tags() async throws -> [TagRow] { try await get("/api/tags") }

    func saveTag(id: Int?, name: String, color: String) async throws -> TagRow {
        let data = try await request(id == nil ? "POST" : "PUT", id.map { "/api/tags/\($0)" } ?? "/api/tags",
                                     body: TagInput(name: name, color: color))
        do { return try Wire.decoder.decode(TagRow.self, from: data) } catch { throw BekciError.decoding }
    }

    func deleteTag(id: Int, signer: ConfirmSigner?) async throws {
        _ = try await request("DELETE", "/api/tags/\(id)", signer: signer)
    }
}

// MARK: Örnek panel

extension DemoAPI: ProbesTagsAPI {
    /// Daha fazla satırındaki üç nokta ile aynı kimlik ve adlar; Frankfurt eski sürümde.
    func probes() async throws -> [ProbeRow] {
        let n = demoNow
        func upd(_ old: Bool) -> ProbeRow.Update {
            .init(state: old ? (demoProbeRequested ? "updating" : "outdated") : "current", panel: "1.10.0", note: nil,
                  requested: old && demoProbeRequested)
        }
        let old = !demoProbeUpdated
        return [
            ProbeRow(id: 1, name: L("demo.loc.ist"), active: true, online: true, lastSeenAt: n - 12, version: "1.10.0",
                     region: "Türkiye", code: "IST1", lastIp: "185.210.92.14", monitorCount: 18, update: upd(false)),
            ProbeRow(id: 2, name: "Paris", active: true, online: true, lastSeenAt: n - 8, version: "1.10.0",
                     region: "Fransa", code: "PAR1", lastIp: "51.158.64.20", monitorCount: 14, update: upd(false)),
            ProbeRow(id: 3, name: "Frankfurt", active: true, online: true, lastSeenAt: n - 21, version: old ? "1.9.0" : "1.10.0",
                     region: "Almanya", code: "FRA1", lastIp: "88.198.40.7", monitorCount: 9, update: upd(old)),
        ]
    }

    func mesh() async throws -> MeshMatrix {
        let nodes = [MeshMatrix.Node(id: 0, name: L("demo.loc.main")), .init(id: 1, name: L("demo.loc.ist")),
                     .init(id: 2, name: "Paris"), .init(id: 3, name: "Frankfurt")]
        let rtt: [Set<Int>: Int] = [[1, 2]: 54, [1, 3]: 41, [2, 3]: 12]
        var links: [MeshMatrix.Link] = []
        for a in nodes { for b in nodes where a.id != b.id {
            let r = (a.id == 0 || b.id == 0) ? nil : rtt[[a.id, b.id]]
            // Paris'ten Frankfurt'a tek yön kopuk (örnek bulgu).
            let down = a.id == 2 && b.id == 3 && scenarioIsProblem
            links.append(.init(src: a.id, dst: b.id, state: down ? "down" : "up", rttMs: down ? nil : r,
                               lastOkAt: down ? demoNow - 260 : nil))
        } }
        return MeshMatrix(active: true, nodes: nodes, links: links)
    }

    func updateProbe(id: Int) async throws -> ProbeRow {
        try await Task.sleep(nanoseconds: 400_000_000)
        if id == 3 { demoProbeRequested = true }
        guard let p = try await probes().first(where: { $0.id == id }) else { throw BekciError.server("404") }
        return p
    }

    func updateAllProbes(signer: ConfirmSigner?) async throws -> Int {
        try await Task.sleep(nanoseconds: 400_000_000)
        let n = demoProbeUpdated || demoProbeRequested ? 0 : 1
        demoProbeRequested = true
        return n
    }

    func tags() async throws -> [TagRow] {
        if demoTagRows == nil {
            demoTagRows = [
                TagRow(id: 1, name: "Web", color: "#2563eb", monitorCount: 6),
                TagRow(id: 2, name: "E-posta", color: "#ec4899", monitorCount: 2),
                TagRow(id: 3, name: "Altyapı", color: "#14b8a6", monitorCount: 4),
                TagRow(id: 4, name: L("demo.tag.customer"), color: "#a16207", monitorCount: 3),
                TagRow(id: 5, name: "Veritabanı", color: "#0ea5e9", monitorCount: 3),
                TagRow(id: 6, name: "DNS", color: "#84cc16", monitorCount: 2),
                TagRow(id: 7, name: L("demo.tag.critical"), color: "#ef4444", monitorCount: 5),
                TagRow(id: 8, name: "Test", color: "#64748b", monitorCount: 0),
                TagRow(id: 9, name: "Mobil API", color: "#f97316", monitorCount: 1),
            ]
        }
        return demoTagRows ?? []
    }

    func saveTag(id: Int?, name: String, color: String) async throws -> TagRow {
        var list = try await tags()
        let n = name.trimmingCharacters(in: .whitespaces)
        guard !n.isEmpty else { throw BekciError.server(L("tags.nameRequired")) }
        if list.contains(where: { $0.name.lowercased() == n.lowercased() && $0.id != id }) {
            throw BekciError.server(L("tags.duplicate"))
        }
        if let id, let i = list.firstIndex(where: { $0.id == id }) {
            list[i].name = n
            list[i].color = color
            demoTagRows = list
            return list[i]
        }
        let t = TagRow(id: (list.map(\.id).max() ?? 0) + 1, name: n, color: color, monitorCount: 0)
        demoTagRows = list + [t]
        return t
    }

    func deleteTag(id: Int, signer: ConfirmSigner?) async throws {
        demoTagRows = try await tags().filter { $0.id != id }
    }
}
