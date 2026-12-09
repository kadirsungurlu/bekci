import Foundation

/// Ana ekranın tek cesur öğesi: durum cümlesi. Metin burada üretilmez; yapı üretilir ve
/// görünüm yerelleştirir. Böylece cümle mantığı dilden bağımsız sınanır.
struct StatusSentence: Equatable {
    enum Severity: Equatable { case calm, degraded, down }

    enum Line: Equatable {
        case empty                              // izlenen bir şey yok
        case allOk(monitors: Int, servers: Int) // sorunsuz
        case monitorsDown(Int)
        case serversWarning(Int)
    }

    var severity: Severity
    var lines: [Line]

    static func make(home: Home, serverCount: Int) -> StatusSentence {
        let listed = home.problemMonitors.count
        let downCount = listed + (home.problemMonitorsMore == true ? max(0, home.summary.down - listed) : 0)
        let warn = home.problemServers.count
        var lines: [Line] = []
        if downCount > 0 { lines.append(.monitorsDown(downCount)) }
        if warn > 0 { lines.append(.serversWarning(warn)) }
        if !lines.isEmpty {
            return StatusSentence(severity: downCount > 0 ? .down : .degraded, lines: lines)
        }
        let monitors = home.summary.total - home.summary.paused
        if monitors <= 0 && serverCount <= 0 {
            return StatusSentence(severity: .calm, lines: [.empty])
        }
        return StatusSentence(severity: .calm, lines: [.allOk(monitors: max(monitors, 0), servers: serverCount)])
    }
}

/// Son 24 saatin şeridi: yarım saatlik 48 dilim. Dilimde en az bir kesinti varsa dolu.
enum Strip {
    static let slots = 48

    /// - Returns: eskiden yeniye 48 değer; `nil` veri yok, `true` kesinti var, `false` sorunsuz.
    static func buckets(points: [SeriesPoint], now: Int) -> [Bool?] {
        var out = [Bool?](repeating: nil, count: slots)
        let span = 24 * 3600
        let slotLen = span / slots
        let start = now - span
        for p in points where p.t >= start && p.t <= now {
            let i = min(slots - 1, max(0, (p.t - start) / slotLen))
            let isDown = p.s == MonitorStatus.down
            if isDown { out[i] = true } else if out[i] == nil { out[i] = false }
        }
        return out
    }
}

enum Fmt {
    /// "18 dk", "2 sa 5 dk", "3 g". Kısaltmalar yerelleştirilir.
    static func duration(_ seconds: Int) -> String {
        let s = max(0, seconds)
        if s < 60 { return L("dur.seconds", s) }
        let m = s / 60
        if m < 60 { return L("dur.minutes", m) }
        let h = m / 60
        if h < 24 {
            let rest = m % 60
            return rest == 0 ? L("dur.hours", h) : L("dur.hoursMinutes", h, rest)
        }
        return L("dur.days", h / 24)
    }

    /// Cümle içi küçük sayı: 1-9 yazıyla ("iki durum sayfası" / "two status pages"), üstü rakamla.
    static func countWord(_ n: Int) -> String {
        guard (1...9).contains(n) else { return "\(n)" }
        let f = NumberFormatter()
        f.numberStyle = .spellOut
        f.locale = Locale(identifier: Bundle.main.preferredLocalizations.first ?? "tr")
        return f.string(from: NSNumber(value: n)) ?? "\(n)"
    }

    /// Form değerleri: 2 dakikaya kadar "90 sn", üstü duration ("5 dk").
    static func seconds(_ s: Int) -> String {
        s < 120 ? L("dur.seconds", s) : duration(s)
    }

    /// "0,98 sn" (en çok iki ondalık, yerel ayraç).
    static func secondsFrac(_ v: Double) -> String {
        L("dur.secondsText", v.formatted(.number.precision(.fractionLength(0...2))))
    }

    static func time(_ unix: Int) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        f.dateStyle = .none
        f.timeStyle = .short
        return f.string(from: Date(timeIntervalSince1970: TimeInterval(unix)))
    }

    static func relative(_ unix: Int, now: Int) -> String {
        let f = RelativeDateTimeFormatter()
        f.unitsStyle = .full
        f.locale = Locale.current
        return f.localizedString(for: Date(timeIntervalSince1970: TimeInterval(unix)), relativeTo: Date(timeIntervalSince1970: TimeInterval(now)))
    }

    static func dayTitle(_ unix: Int, now: Int) -> String {
        let cal = Calendar.current
        let d = Date(timeIntervalSince1970: TimeInterval(unix))
        if cal.isDate(d, inSameDayAs: Date(timeIntervalSince1970: TimeInterval(now))) { return L("day.today") }
        if let y = cal.date(byAdding: .day, value: -1, to: Date(timeIntervalSince1970: TimeInterval(now))), cal.isDate(d, inSameDayAs: y) {
            return L("day.yesterday")
        }
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate("dMMMMEEEE")
        return f.string(from: d)
    }

    static func percent(_ v: Double?) -> String {
        guard let v else { return "-" }
        return L("fmt.percent", Int(v.rounded()))
    }
}

/// Yerelleştirilmiş metin (String Catalog: Localizable.xcstrings). Biçim bağımsız değişkenleri %d ve %@ ile.
func L(_ key: String, _ args: CVarArg...) -> String {
    let format = NSLocalizedString(key, comment: "")
    if args.isEmpty { return format }
    return String(format: format, locale: Locale.current, arguments: args)
}

extension Fmt {
    /// "%99,95" (tr) / "99.95%" (en); yoksa tire.
    static func pct(_ v: Double?) -> String {
        guard let v else { return "-" }
        let f = NumberFormatter()
        f.locale = Locale.current
        f.minimumFractionDigits = 2
        f.maximumFractionDigits = 2
        return L("monitors.uptime", f.string(from: NSNumber(value: v)) ?? String(format: "%.2f", v))
    }
}
