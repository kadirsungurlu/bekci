import ActivityKit
import Foundation

/// Canlı Etkinlik (545): açık olay kilit ekranında ve Dynamic Island'da.
/// Alan adları panelin yüküyle birebir aynı olmalı (internal/api/ios_activity.go:
/// activityAttrs, activityState); panel uzaktan başlatırken "attributes-type"
/// olarak bu türün adını gönderir.
struct IncidentActivityAttributes: ActivityAttributes {
    struct ContentState: Codable, Hashable {
        /// open | acked | snoozed | resolved
        var status: String
        /// Olay başlangıcı (unix saniye).
        var started: Int
        /// Kapanış (unix saniye), yalnız resolved.
        var ended: Int?
        /// Onaylayan kullanıcı.
        var by: String?
        /// Susturma bitişi (unix saniye).
        var until: Int?
    }

    var incidentID: Int
    var title: String
    /// monitor | server | manual
    var kind: String
}

extension IncidentActivityAttributes.ContentState {
    init(incident i: Incident, now: Int) {
        if !i.isOpen {
            self.init(status: "resolved", started: i.startedAt, ended: i.resolvedAt)
        } else if i.isSnoozed(now: now) {
            self.init(status: "snoozed", started: i.startedAt, until: i.snoozedUntil)
        } else if i.isAcked {
            self.init(status: "acked", started: i.startedAt, by: i.ackedBy)
        } else {
            self.init(status: "open", started: i.startedAt)
        }
    }

    var startDate: Date { Date(timeIntervalSince1970: TimeInterval(started)) }

    var resolved: Bool { status == "resolved" }

    /// Kısa durum adı (TR/EN).
    var statusText: String {
        switch status {
        case "acked": return L("activity.acked")
        case "snoozed": return L("activity.snoozed")
        case "resolved": return L("activity.resolved")
        default: return L("activity.open")
        }
    }

    /// İkinci satır: kim onayladı, susturma ne zaman biter, toplam süre.
    var detailText: String? {
        switch status {
        case "acked":
            if let by, !by.isEmpty { return L("activity.ackedBy", by) }
        case "snoozed":
            if let until {
                let f = DateFormatter()
                f.locale = Locale.current
                f.timeStyle = .short
                return L("activity.until", f.string(from: Date(timeIntervalSince1970: TimeInterval(until))))
            }
        case "resolved":
            if let ended { return L("activity.lasted", Fmt.duration(ended - started)) }
        default:
            break
        }
        return nil
    }
}

extension IncidentActivityAttributes {
    var link: URL { URL(string: "bekci://olay/\(incidentID)")! }
}
