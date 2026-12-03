import Foundation

/// Disk dolma tahmini (GET /api/servers, disk_forecast[]). status "growing" ise days dolu.
struct DiskForecast: Decodable, Equatable {
    var mount: String
    var status: String
    var days: Double?
    var perDay: Double?
    var used: Double?
    var total: Double?

    var isGrowing: Bool { status == "growing" && (days ?? -1) >= 0 }
}

/// Sunucu uyarı kuralı (GET /api/servers/{id} alerts[]).
struct ServerAlertRule: Decodable, Equatable {
    var metric: String
    var threshold: Double
    var warnThreshold: Double?
    var mount: String?
    var active: Bool?
    var firing: Bool?
    /// Süre (dk); yönetim formu (540) kullanır.
    var minutes: Int? = nil

    /// Grafikte çizilen eşik: uyarı eşiği varsa o, yoksa kritik eşik.
    var chartThreshold: Double { (warnThreshold ?? 0) > 0 ? warnThreshold! : threshold }
}

/// Sunucu ayrıntısı: liste satırı + kurallar.
struct ServerDetailInfo: Decodable, Equatable {
    var item: ServerItem
    var alerts: [ServerAlertRule]

    init(item: ServerItem, alerts: [ServerAlertRule]) {
        self.item = item
        self.alerts = alerts
    }

    init(from decoder: Decoder) throws {
        item = try ServerItem(from: decoder)
        let c = try decoder.container(keyedBy: K.self)
        alerts = (try? c.decodeIfPresent([ServerAlertRule].self, forKey: .alerts)) ?? []
    }

    private enum K: String, CodingKey { case alerts }

    /// Metrik için etkin kuralın eşiği (disk: "/" ya da tüm bölümler).
    func threshold(_ metric: String) -> Double? {
        let names = metric == "mem" ? ["mem", "memory"] : [metric]
        let rules = alerts.filter { names.contains($0.metric) && $0.active != false }
        let rule = rules.first { ($0.mount ?? "").isEmpty || $0.mount == "/" }
        return rule?.chartThreshold
    }
}

/// /stats noktası. lite=1 (cpu, mem, disk yüzde) ve tam seri (mem_used/mem_total, disk_pct) aynı türe çözülür;
/// eski panel lite'ı bilmiyorsa tam seri gelir.
struct ServerSeriesPoint: Decodable, Equatable, Identifiable {
    var t: Int
    var cpu: Double?
    var mem: Double?
    var disk: Double?
    var id: Int { t }

    init(t: Int, cpu: Double?, mem: Double?, disk: Double?) {
        self.t = t; self.cpu = cpu; self.mem = mem; self.disk = disk
    }

    init(from decoder: Decoder) throws {
        let c = try decoder.container(keyedBy: K.self)
        t = try c.decode(Int.self, forKey: .t)
        cpu = try? c.decodeIfPresent(Double.self, forKey: .cpu)
        if let m = try? c.decodeIfPresent(Double.self, forKey: .mem) {
            mem = m
        } else if let u = try? c.decodeIfPresent(Double.self, forKey: .memUsed),
                  let tot = try? c.decodeIfPresent(Double.self, forKey: .memTotal), tot > 0 {
            mem = u / tot * 100
        }
        disk = (try? c.decodeIfPresent(Double.self, forKey: .disk)) ?? (try? c.decodeIfPresent(Double.self, forKey: .diskPct))
    }

    private enum K: String, CodingKey { case t, cpu, mem, disk, memUsed, memTotal, diskPct }
}

struct ServerSeries: Decodable, Equatable {
    var from: Int?
    var to: Int?
    var interval: Int?
    var points: [ServerSeriesPoint]

    /// Tam seride (lite'sız) nokta çok olabilir: en çok n kovaya ortalamayla indirilir.
    func reduced(to n: Int = 96) -> [ServerSeriesPoint] {
        guard points.count > n, let a = points.first?.t, let b = points.last?.t, b > a else { return points }
        let width = Double(b - a + 1) / Double(n)
        var out: [ServerSeriesPoint] = []
        var bucket: [ServerSeriesPoint] = []
        var idx = 0
        func flush() {
            guard let f = bucket.first else { return }
            func avg(_ k: KeyPath<ServerSeriesPoint, Double?>) -> Double? {
                let v = bucket.compactMap { $0[keyPath: k] }
                return v.isEmpty ? nil : v.reduce(0, +) / Double(v.count)
            }
            out.append(ServerSeriesPoint(t: f.t, cpu: avg(\.cpu), mem: avg(\.mem), disk: avg(\.disk)))
            bucket.removeAll()
        }
        for p in points {
            let i = min(n - 1, Int(Double(p.t - a) / width))
            if i != idx { flush(); idx = i }
            bucket.append(p)
        }
        flush()
        return out
    }
}

/// Sunucu zaman çizelgesi olayı (GET /api/servers/{id}/timeline).
struct ServerTimelineEvent: Decodable, Equatable, Identifiable {
    var time: Int
    var kind: String
    var subject: String?
    var level: String?
    var id: String { "\(time)-\(kind)-\(subject ?? "")" }

    var title: String {
        let key = "srvev." + kind
        return NSLocalizedString(key, comment: "") == key ? kind : L(key)
    }
}

struct ServerTimeline: Decodable, Equatable {
    var events: [ServerTimelineEvent]
}

/// GET /api/servers/{id}/security (yalnız okunan alanlar).
struct ServerSecurityDetail: Decodable, Equatable {
    struct Package: Decodable, Equatable {
        var name: String
        var security: Bool?
        var firstSeen: Int?
    }
    var receivedAt: Int?
    var packages: [Package]?

    /// Bekleyen en eski güncellemenin ilk görüldüğü an.
    var oldestPending: Int? { packages?.compactMap(\.firstSeen).filter { $0 > 0 }.min() }
}
