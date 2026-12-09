import SwiftUI
import WidgetKit

// Ana ekran widget'ları ve kilit ekranı aksesuarları (MOBIL-TASARIM-2 5, 6.2; taslak "Ana ekran widget'ları").
// Uygulama da derler: ekran görüntüsü testleri WidgetGallery ile aynı görünümleri çizer.

enum WidgetContent: Equatable {
    case signedOut
    case empty
    case data(WidgetSnapshot)
}

extension WidgetSnapshot {
    init(time: Int, d30: [Int], h24: [Int], uptime24h: Double?, incidents30d: Int, downCount: Int, problems: [Problem]) {
        self.time = time
        self.d30 = d30
        self.h24 = h24
        self.uptime24h = uptime24h
        self.incidents30d = incidents30d
        self.badHours = h24.filter { $0 > 0 }.count
        self.downCount = downCount
        self.problems = problems
    }

    /// Widget galerisinde (yer tutucu) görünen örnek: sorunsuz kadran.
    static let sample = WidgetSnapshot(time: 0, d30: Array(repeating: 0, count: 30), h24: Array(repeating: 0, count: 24),
                                       uptime24h: 99.98, incidents30d: 4, downCount: 0, problems: [])

    var dialText: String {
        L("dial.a11y", nowDown ? L("dial.now.down", downCount) : L("dial.now.ok"), badHours, incidents30d)
    }

    var headline: String { nowDown ? L("widget.outages", downCount) : L("dial.now.ok") }

    func subline(now: Int) -> String {
        if nowDown { return longest(now: now).map { L("widget.longest", Fmt.duration($0)) } ?? "" }
        return L("widget.uptime24", Fmt.pct(uptime24h))
    }

    func durationText(_ p: Problem, now: Int) -> String {
        duration(of: p, now: now).map { Fmt.duration($0) } ?? ""
    }

    /// Küçük widget ve kilit ekranı dokunuşu: en uzun kesintinin olayı, yoksa uygulama.
    var primaryLink: URL? { problems.first?.link }
}

struct WidgetBody: View {
    var content: WidgetContent
    var family: WidgetFamily
    var now: Int

    var body: some View {
        switch content {
        case .signedOut:
            message(L("widget.signedOut"))
        case .empty:
            message(L("widget.noData"))
        case .data(let s):
            switch family {
            case .systemMedium: MediumWidgetView(s: s, now: now)
            case .accessoryCircular: LockDialView(s: s)
            case .accessoryRectangular: LockRectView(s: s, now: now)
            case .accessoryInline: LockInlineView(s: s)
            default: SmallWidgetView(s: s, now: now)
            }
        }
    }

    @ViewBuilder private func message(_ text: String) -> some View {
        switch family {
        case .accessoryInline:
            Text(text)
        case .accessoryCircular:
            ZStack {
                AccessoryWidgetBackground()
                BrandMark(color: .primary).padding(10)
            }
            .accessibilityLabel(text)
        case .accessoryRectangular:
            VStack(alignment: .leading, spacing: 2) {
                Text("Bekci").font(.headline).widgetAccentable()
                Text(text).font(.caption).lineLimit(2)
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        default:
            VStack(alignment: .leading, spacing: 8) {
                BrandMark(color: Theme.ink).frame(width: 44, height: 44)
                Spacer(minLength: 0)
                Text(text)
                    .font(.subheadline.weight(.semibold))
                    .fixedSize(horizontal: false, vertical: true)
            }
            .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        }
    }
}

/// Küçük: kadran + kısa durum ("Sorunsuz / 24 saat %99,98" ya da "2 kesinti / en uzunu 18 dk").
struct SmallWidgetView: View {
    var s: WidgetSnapshot
    var now: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            WatchDial(d30: s.d30, h24: s.h24, nowDown: s.nowDown, size: 84,
                      centerText: s.nowDown ? "\(s.downCount)" : nil, accessibilityText: s.dialText)
            Spacer(minLength: 4)
            VStack(alignment: .leading, spacing: 1) {
                Text(s.headline)
                    .font(.subheadline.weight(.semibold))
                    .foregroundStyle(s.nowDown ? Theme.down : Color.primary)
                Text(s.subline(now: now))
                    .font(.caption)
                    .foregroundStyle(.secondary)
                    .monospacedDigit()
            }
            .lineLimit(1)
            .minimumScaleFactor(0.8)
            .accessibilityElement(children: .combine)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity, alignment: .leading)
        .widgetURL(s.primaryLink)
    }
}

/// Orta: kadran + en çok 3 sorunlu izleyici (ad, süre, satır çizgisi) ya da sorunsuz cümlesi.
struct MediumWidgetView: View {
    var s: WidgetSnapshot
    var now: Int

    var body: some View {
        HStack(spacing: 14) {
            WatchDial(d30: s.d30, h24: s.h24, nowDown: s.nowDown, size: 104,
                      centerText: s.nowDown ? "\(s.downCount)" : nil, accessibilityText: s.dialText)
            VStack(alignment: .leading, spacing: 10) {
                if s.problems.isEmpty {
                    VStack(alignment: .leading, spacing: 2) {
                        Text(s.headline).font(.headline)
                        Text(s.subline(now: now)).font(.subheadline).foregroundStyle(.secondary).monospacedDigit()
                        Text(L("widget.inc30", s.incidents30d)).font(.subheadline).foregroundStyle(.secondary)
                    }
                    .accessibilityElement(children: .combine)
                } else {
                    let alerts = s.alerts ?? []
                    ForEach(s.problems.prefix(alerts.isEmpty ? 3 : 2)) { p in
                        Link(destination: p.link) { row(p) }
                    }
                    if let a = alerts.first {
                        Link(destination: a.link) { alertRow(a) }
                    }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
        }
        .frame(maxWidth: .infinity, maxHeight: .infinity)
        .widgetURL(s.primaryLink)
    }

    private func row(_ p: WidgetSnapshot.Problem) -> some View {
        let dur = s.durationText(p, now: now)
        return VStack(alignment: .leading, spacing: 2) {
            HStack(spacing: 6) {
                Text(p.name)
                    .foregroundStyle(Color.primary)
                    .lineLimit(1)
                    .truncationMode(.middle)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(dur).foregroundStyle(Theme.down).monospacedDigit()
            }
            .font(.caption.weight(.semibold))
            GeometryReader { g in
                // Kesinti çubuğu: süreyle orantılı (30 dk = satırın %70'i), solunda son kontrollerin çizgisi.
                let secs = Double(s.duration(of: p, now: now) ?? 0)
                let bar = g.size.width * min(0.7, max(0.12, secs / 1800 * 0.7))
                HStack(alignment: .center, spacing: 6) {
                    if !p.pings.isEmpty {
                        RowLine(values: p.pings, down: p.pings.map { $0 == nil }, stroke: Theme.line,
                                accessibilityText: L("widget.row.a11y", p.name, dur))
                            .clipped()
                    } else {
                        Spacer(minLength: 0)
                    }
                    Capsule().fill(Theme.down).frame(width: bar, height: 4)
                }
            }
            .frame(height: 14)
        }
        .accessibilityElement(children: .combine)
        .accessibilityLabel(L("widget.row.a11y", p.name, dur))
    }

    /// Sunucu uyarısı: ad + "disk %91", altında doluluk ölçeği ve eşik çentiği.
    private func alertRow(_ a: WidgetSnapshot.Alert) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            HStack(spacing: 6) {
                Text(a.name).foregroundStyle(Color.primary).lineLimit(1)
                    .frame(maxWidth: .infinity, alignment: .leading)
                Text(a.label).foregroundStyle(Theme.degraded).monospacedDigit().lineLimit(1)
            }
            .font(.caption.weight(.semibold))
            if let v = a.value, v <= 100 {
                GeometryReader { g in
                    let w = g.size.width
                    ZStack(alignment: .leading) {
                        Capsule().fill(Theme.ink.opacity(0.1)).frame(height: 4)
                        Capsule().fill(Theme.degraded).frame(width: w * CGFloat(v / 100), height: 4)
                        if let t = a.threshold, t <= 100 {
                            Rectangle().fill(Theme.ink.opacity(0.6)).frame(width: 1.5, height: 9)
                                .offset(x: w * CGFloat(t / 100) - 0.75)
                        }
                    }
                    .frame(height: 9)
                }
                .frame(height: 9)
            }
        }
        .accessibilityElement(children: .combine)
        .accessibilityLabel("\(a.name), \(a.label)")
    }
}

/// Kilit ekranı yuvarlak: kadranın tek renk hali; dilimler yalnız kesintili saatlerde dolu.
struct LockDialView: View {
    var s: WidgetSnapshot

    var body: some View {
        GeometryReader { g in
            let size = min(g.size.width, g.size.height)
            ZStack {
                AccessoryWidgetBackground()
                ring(s.d30, inner: 20.9 / 30, outer: 27.5 / 30, gap: 4)
                ring(s.h24, inner: 13.4 / 30, outer: 19.5 / 30, gap: 5)
                ZStack {
                    Circle().fill(Color.primary)
                    if s.nowDown {
                        Text("\(s.downCount)")
                            .font(.system(size: size * 0.2, weight: .semibold))
                            .monospacedDigit()
                            .minimumScaleFactor(0.5)
                            .blendMode(.destinationOut)
                    }
                }
                .compositingGroup()
                .frame(width: size * 11 / 30, height: size * 11 / 30)
                .widgetAccentable()
            }
            .frame(width: size, height: size)
            .position(x: g.size.width / 2, y: g.size.height / 2)
        }
        .accessibilityElement()
        .accessibilityLabel(s.dialText)
        .widgetURL(s.primaryLink)
    }

    private func ring(_ values: [Int], inner: CGFloat, outer: CGFloat, gap: Double) -> some View {
        let n = max(values.count, 1)
        let step = 360.0 / Double(n)
        return ZStack {
            ForEach(Array(values.enumerated()), id: \.offset) { i, v in
                ArcSlice(inner: inner, outer: outer, start: Double(i) * step + gap / 2, end: Double(i + 1) * step - gap / 2)
                    .fill(Color.primary.opacity(v == 2 ? 1 : v == 1 ? 0.6 : 0.28))
            }
        }
    }
}

/// Kilit ekranı dikdörtgen: durum cümlesi + en çok iki kesinti satırı.
struct LockRectView: View {
    var s: WidgetSnapshot
    var now: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 1) {
            Text(s.nowDown ? L("widget.lock.down", s.downCount) : L("dial.now.ok"))
                .font(.headline)
                .widgetAccentable()
            if s.nowDown {
                ForEach(s.problems.prefix(2)) { p in
                    Text(L("widget.lock.row", p.name, s.durationText(p, now: now)))
                }
            } else {
                Text(s.subline(now: now)).monospacedDigit()
                Text(L("widget.inc30", s.incidents30d))
            }
        }
        .font(.caption)
        .lineLimit(1)
        .frame(maxWidth: .infinity, alignment: .leading)
        .accessibilityElement(children: .combine)
        .widgetURL(s.primaryLink)
    }
}

/// Kilit ekranı satır içi (saatin üstü).
struct LockInlineView: View {
    var s: WidgetSnapshot

    var body: some View {
        if s.nowDown {
            Label(L("widget.lock.down", s.downCount), systemImage: "exclamationmark.circle")
        } else {
            Label(L("widget.inline.ok"), systemImage: "checkmark.circle")
        }
    }
}
