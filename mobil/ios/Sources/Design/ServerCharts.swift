import Charts
import SwiftUI

// Olaylar ve sunucu ekranları (MOBIL-TASARIM-2, denetim-mobil/tasarim2/taslak.html):
// ThresholdMiniChart (Swift Charts, ServerManageViews kullanır) + taslak bileşenleri ve Canvas grafikleri
// (TZ*: renkler, geri düğmesi, satır grubu, zaman çizelgesi, kesinti çubukları, olay penceresi, kıvılcım, ölçek, tahmin).

struct ValuePoint: Identifiable, Equatable {
    var date: Date
    var value: Double
    var id: Date { date }
}

/// Eşikli küçük grafik (sunucu ayrıntısı): 0-100 ölçek, kesikli eşik, eşik üstü kehribar dolgu.
/// Aynı xDomain verilerek üç grafik aynı zaman ekseninde hizalanır.
struct ThresholdMiniChart: View {
    var points: [ValuePoint]
    var threshold: Double?
    var xDomain: ClosedRange<Date>
    var showAxis: Bool
    var accessibilityText: String

    var body: some View {
        Chart {
            if let t = threshold {
                // Eşiğin altında alan yüksekliği sıfır: yalnız aşan kısım boyanır.
                ForEach(points) { p in
                    AreaMark(x: .value("t", p.date), yStart: .value("%", t), yEnd: .value("%", max(p.value, t)))
                        .foregroundStyle(Theme.degraded.opacity(0.22))
                        .interpolationMethod(.monotone)
                }
                RuleMark(y: .value("eşik", t))
                    .foregroundStyle(Theme.degraded)
                    .lineStyle(StrokeStyle(lineWidth: 1, dash: [3, 3]))
            }
            ForEach(points) { p in
                LineMark(x: .value("t", p.date), y: .value("%", p.value))
                    .foregroundStyle(Theme.line)
                    .lineStyle(StrokeStyle(lineWidth: 1.3, lineCap: .round, lineJoin: .round))
                    .interpolationMethod(.monotone)
            }
            RuleMark(y: .value("0", 0)).foregroundStyle(Theme.track).lineStyle(StrokeStyle(lineWidth: 0.5))
        }
        .chartYScale(domain: 0...100)
        .chartXScale(domain: xDomain)
        .chartYAxis(.hidden)
        .chartXAxis {
            AxisMarks(values: .automatic(desiredCount: 3)) { v in
                AxisValueLabel(anchor: .topTrailing) {
                    if let d = v.as(Date.self) { Text(d.formatted(date: .omitted, time: .shortened)).font(.caption2) }
                }
            }
        }
        .chartXAxis(showAxis ? .visible : .hidden)
        .frame(height: showAxis ? 64 : 46)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
        .accessibilityChartDescriptor(self)
    }
}

extension ThresholdMiniChart: AXChartDescriptorRepresentable {
    func makeChartDescriptor() -> AXChartDescriptor {
        let a = xDomain.lowerBound.timeIntervalSince1970, b = max(xDomain.upperBound.timeIntervalSince1970, a + 1)
        let x = AXNumericDataAxisDescriptor(title: L("chart.time"), range: a...b, gridlinePositions: []) { v in
            Date(timeIntervalSince1970: v).formatted(date: .abbreviated, time: .shortened)
        }
        let y = AXNumericDataAxisDescriptor(title: L("chart.percent"), range: 0...100, gridlinePositions: threshold.map { [$0] } ?? []) { v in
            L("fmt.percent", Int(v.rounded()))
        }
        let s = AXDataSeriesDescriptor(name: L("chart.percent"), isContinuous: true,
                                       dataPoints: points.map { AXDataPoint(x: $0.date.timeIntervalSince1970, y: $0.value) })
        return AXChartDescriptor(title: accessibilityText, summary: accessibilityText, xAxis: x, yAxis: y, additionalAxes: [], series: [s])
    }
}

// MARK: - Taslak renkleri (açık / koyu, taslak CSS değişkenleri)

enum TZ {
    private static func rgba(_ l: (CGFloat, CGFloat, CGFloat, CGFloat), _ d: (CGFloat, CGFloat, CGFloat, CGFloat)) -> Color {
        Color(UIColor { tc in
            let c = tc.userInterfaceStyle == .dark ? d : l
            return UIColor(red: c.0 / 255, green: c.1 / 255, blue: c.2 / 255, alpha: c.3)
        })
    }
    static let ink2 = rgba((60, 60, 67, 0.62), (235, 235, 245, 0.60))
    static let ink3 = rgba((60, 60, 67, 0.30), (235, 235, 245, 0.28))
    static let sep = rgba((60, 60, 67, 0.16), (84, 84, 88, 0.55))
    static let track = rgba((60, 60, 67, 0.10), (255, 255, 255, 0.10))
    static let quiet = rgba((118, 118, 128, 0.12), (118, 118, 128, 0.24))
    static let fill = rgba((28, 31, 36, 0.055), (255, 255, 255, 0.07))
    static let line = rgba((28, 31, 36, 0.72), (242, 243, 245, 0.78))
    static let downFill = rgba((217, 45, 32, 0.10), (249, 112, 102, 0.14))
    static let warnFill = rgba((181, 71, 8, 0.12), (253, 176, 34, 0.14))
    static let bg = Color.dynamic(light: 0xF2F2F7, dark: 0x000000)
    static let surface = Color.dynamic(light: 0xFFFFFF, dark: 0x1C1C1E)
    static let down = Color.dynamic(light: 0xD92D20, dark: 0xF97066)
    static let warn = Color.dynamic(light: 0xB54708, dark: 0xFDB022)
    static let ok = Color.dynamic(light: 0x0E9F6E, dark: 0x0E9F6E)

    /// Taslak .sec h3 boşluğu: üstte 26, altta 8.
    static let secTop: CGFloat = 26
}

// MARK: - Başlıklar, düğmeler

/// .lt: büyük başlık (34 kalın) + sağda isteğe bağlı daire düğme; durum çubuğuna yakın (üst 6, alt 14).
struct TZLargeTitle<Trailing: View>: View {
    var text: String
    @ViewBuilder var trailing: Trailing
    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            Text(text).font(.system(size: 34, weight: .bold)).tracking(-0.34).lineLimit(1).minimumScaleFactor(0.7)
                .accessibilityAddTraits(.isHeader)
            Spacer(minLength: 0)
            trailing
        }
        .padding(.top, 6).padding(.bottom, 14)
    }
}

/// .plus: 40 pt yüzey dairesi, 0,5 ayırıcı halkası, 16 pt artı (çizgi 2,2).
struct TZPlusIcon: View {
    var body: some View {
        Canvas { ctx, size in
            let c = CGPoint(x: size.width / 2, y: size.height / 2)
            var p = Path()
            p.move(to: CGPoint(x: c.x - 8, y: c.y)); p.addLine(to: CGPoint(x: c.x + 8, y: c.y))
            p.move(to: CGPoint(x: c.x, y: c.y - 8)); p.addLine(to: CGPoint(x: c.x, y: c.y + 8))
            ctx.stroke(p, with: .color(Theme.ink), style: StrokeStyle(lineWidth: 2.2, lineCap: .round))
        }
        .frame(width: 40, height: 40)
        .background(TZ.surface, in: Circle())
        .overlay(Circle().strokeBorder(TZ.sep, lineWidth: 0.5))
        .contentShape(Circle())
    }
}

/// Daire içinde SF Symbol (ayrıntı ekranlarında "..." menüsü); geri düğmesiyle aynı 44 pt.
struct TZCircleSymbol: View {
    var systemName: String
    var body: some View {
        Image(systemName: systemName)
            .font(.system(size: 17, weight: .semibold))
            .foregroundStyle(Theme.ink)
            .frame(width: 44, height: 44)
            .background(TZ.surface, in: Circle())
            .overlay(Circle().strokeBorder(TZ.sep, lineWidth: 0.5))
            .contentShape(Circle())
    }
}

/// .nav: 44 pt yükseklik; solda geri dairesi (çizgi 2,6 şeritli ok), sağda isteğe bağlı öğe.
/// Sistem gezinme çubuğu gizli; kaydırarak geri dönüş UINavigationController uzantısıyla korunur.
struct TZNavBar<Trailing: View>: View {
    @Environment(\.dismiss) private var dismiss
    @ViewBuilder var trailing: Trailing
    var body: some View {
        HStack {
            Button { dismiss() } label: {
                Canvas { ctx, size in
                    let o = CGPoint(x: (size.width - 12) / 2 - 1, y: (size.height - 20) / 2)
                    var p = Path()
                    p.move(to: CGPoint(x: o.x + 10, y: o.y + 2))
                    p.addLine(to: CGPoint(x: o.x + 2, y: o.y + 10))
                    p.addLine(to: CGPoint(x: o.x + 10, y: o.y + 18))
                    ctx.stroke(p, with: .color(Theme.ink), style: StrokeStyle(lineWidth: 2.6, lineCap: .round, lineJoin: .round))
                }
                .frame(width: 44, height: 44)
                .background(TZ.surface, in: Circle())
                .overlay(Circle().strokeBorder(TZ.sep, lineWidth: 0.5))
                .contentShape(Circle())
            }
            .buttonStyle(.plain)
            .accessibilityLabel(L("nav.back"))
            .accessibilityIdentifier("nav.back")
            Spacer(minLength: 0)
            trailing
        }
        .frame(height: 44)
        .padding(.bottom, 6)
    }
}

extension TZNavBar where Trailing == EmptyView {
    init() { self.trailing = EmptyView() }
}

/// Gezinme çubuğu gizliyken de kenardan kaydırarak geri dönülsün.
extension UINavigationController: UIGestureRecognizerDelegate {
    override open func viewDidLoad() {
        super.viewDidLoad()
        interactivePopGestureRecognizer?.delegate = self
    }

    public func gestureRecognizerShouldBegin(_ gestureRecognizer: UIGestureRecognizer) -> Bool {
        viewControllers.count > 1
    }
}

/// .sec h3: 20 yarı kalın, üst 26 alt 8.
struct TZSection: View {
    var text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(.system(size: 20, weight: .semibold))
            .padding(.top, TZ.secTop).padding(.bottom, 8)
            .accessibilityAddTraits(.isHeader)
    }
}

/// .grp: liste grup başlığı (15 yarı kalın, ink2; üst 20 alt 8).
struct TZGroupTitle: View {
    var text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text).font(.system(size: 15, weight: .semibold)).foregroundStyle(TZ.ink2)
            .padding(.top, 20).padding(.bottom, 8)
            .accessibilityAddTraits(.isHeader)
    }
}

// MARK: - Satırlar

/// Durum işareti (.mk 14 pt kutu): kare 10 (köşe 2) kesinti, üçgen 12x10 uyarı, nokta 10 sağlıklı,
/// halka 10 (1,5 ink3) bekliyor, 10x3 çubuk bakım.
struct TZMark: View {
    var tone: Tone
    var body: some View {
        Group {
            switch tone {
            case .down: RoundedRectangle(cornerRadius: 2).fill(TZ.down).frame(width: 10, height: 10)
            case .degraded: TriangleShape().fill(TZ.warn).frame(width: 12, height: 10)
            case .maintenance: RoundedRectangle(cornerRadius: 1.5).fill(Theme.maintenance).frame(width: 10, height: 3)
            case .idle: Circle().strokeBorder(TZ.ink3, lineWidth: 1.5).frame(width: 10, height: 10)
            default: Circle().fill(TZ.ok).frame(width: 10, height: 10)
            }
        }
        .frame(width: 14, height: 14)
        .accessibilityHidden(true)
    }
}

/// .list: yüzey, köşe 18; satırlar arası 0,5 ayırıcı soldan 40.
struct TZList<Content: View>: View {
    @ViewBuilder var content: Content
    var body: some View {
        VStack(alignment: .leading, spacing: 0) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TZ.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
    }
}

struct TZRowSep: View {
    var body: some View {
        Rectangle().fill(TZ.sep).frame(height: 0.5).padding(.leading, 40)
    }
}

/// .row .r1: işaret + ad (17, tek satır) + sağda değer (15 ink2); dolgu 11 16 10.
struct TZRow<Below: View>: View {
    var tone: Tone
    var name: String
    var nameBold = false
    var value: String?
    var valueBold = false
    @ViewBuilder var below: Below
    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            HStack(alignment: .center, spacing: 10) {
                TZMark(tone: tone)
                Text(name).font(.system(size: 17, weight: nameBold ? .semibold : .regular)).foregroundStyle(Theme.ink)
                    .lineLimit(1).truncationMode(.tail)
                Spacer(minLength: 8)
                if let value {
                    Text(value).font(.system(size: 15, weight: valueBold ? .semibold : .regular).monospacedDigit())
                        .foregroundStyle(TZ.ink2).lineLimit(1).layoutPriority(1)
                }
            }
            below.padding(.leading, 24)
        }
        .padding(.horizontal, 16).padding(.top, 11).padding(.bottom, 10)
        .frame(maxWidth: .infinity, alignment: .leading)
        .contentShape(Rectangle())
    }
}

extension TZRow where Below == EmptyView {
    init(tone: Tone, name: String, nameBold: Bool = false, value: String?, valueBold: Bool = false) {
        self.tone = tone; self.name = name; self.nameBold = nameBold; self.value = value; self.valueBold = valueBold
        self.below = EmptyView()
    }
}

// MARK: - Zaman çizelgesi (.tl)

struct TZTimelineItem: Identifiable {
    enum Dot { case plain, down, good }
    var id: String
    var time: String
    var dot: Dot
    var title: String
    var detail: String?
}

/// Solda 62 pt saat sütunu (15 ink2), 7 pt nokta (düz ink3, kesinti kırmızı kare, iyi yeşil), başlık 17 ink, ayrıntı 13 ink2.
struct TZTimeline: View {
    var items: [TZTimelineItem]
    var body: some View {
        // 12 saat biçimi ("2:18 PM") 50 pt'ye sığmaz; sütun tüm satırlarda aynı genişlikte büyür (590 Fable 2).
        let timeWidth: CGFloat = items.contains { $0.time.count > 5 } ? 78 : 50
        VStack(alignment: .leading, spacing: 14) {
            ForEach(items) { e in
                HStack(alignment: .top, spacing: 0) {
                    Text(e.time).font(.system(size: 15).monospacedDigit()).foregroundStyle(TZ.ink2)
                        .lineLimit(1).minimumScaleFactor(0.8)
                        .frame(width: timeWidth, alignment: .leading)
                    dot(e.dot).frame(width: 12, height: 20, alignment: .top).padding(.top, 7)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(e.title).font(.system(size: 17)).foregroundStyle(Theme.ink)
                            .fixedSize(horizontal: false, vertical: true)
                        if let d = e.detail, !d.isEmpty {
                            Text(d).font(.system(size: 13)).foregroundStyle(TZ.ink2).fixedSize(horizontal: false, vertical: true)
                        }
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    @ViewBuilder
    private func dot(_ d: TZTimelineItem.Dot) -> some View {
        HStack(spacing: 0) {
            switch d {
            case .down: RoundedRectangle(cornerRadius: 1.5).fill(TZ.down).frame(width: 7, height: 7)
            case .good: Circle().fill(TZ.ok).frame(width: 7, height: 7)
            case .plain: Circle().fill(TZ.ink3).frame(width: 7, height: 7)
            }
            Spacer(minLength: 0)
        }
        .frame(height: 7)
    }
}

// MARK: - Bölümlü seçici (.seg)

struct TZSegmented: View {
    var options: [(tag: String, title: String)]
    @Binding var selection: String
    var body: some View {
        HStack(spacing: 0) {
            ForEach(options.indices, id: \.self) { i in
                let o = options[i]
                let on = o.tag == selection
                Button { selection = o.tag } label: {
                    Text(o.title).font(.system(size: 14, weight: on ? .semibold : .medium)).foregroundStyle(Theme.ink)
                        .frame(maxWidth: .infinity).frame(height: 32)
                        .background {
                            if on {
                                RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Theme.segmentOn)
                                    .shadow(color: .black.opacity(0.12), radius: 1.5, x: 0, y: 1)
                            }
                        }
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(on ? .isSelected : [])
            }
        }
        .padding(2)
        .background(TZ.quiet, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
        .animation(.easeOut(duration: 0.15), value: selection)
    }
}

// MARK: - Canvas çizim yardımcıları (taslak lineChart)

enum TZDraw {
    /// nil değerler ve kesinti noktaları çizgiyi böler.
    static func segments(_ pts: [CGPoint?]) -> [[CGPoint]] {
        var out: [[CGPoint]] = [], cur: [CGPoint] = []
        for p in pts {
            if let p { cur.append(p) } else if !cur.isEmpty { out.append(cur); cur = [] }
        }
        if !cur.isEmpty { out.append(cur) }
        return out
    }

    static func line(_ seg: [CGPoint]) -> Path {
        var p = Path()
        guard let f = seg.first else { return p }
        p.move(to: f)
        for q in seg.dropFirst() { p.addLine(to: q) }
        return p
    }

    static func area(_ seg: [CGPoint], base: CGFloat) -> Path {
        var p = Path()
        guard let f = seg.first, let l = seg.last, seg.count > 1 else { return p }
        p.move(to: CGPoint(x: f.x, y: base))
        for q in seg { p.addLine(to: q) }
        p.addLine(to: CGPoint(x: l.x, y: base))
        p.closeSubpath()
        return p
    }

    static func hline(_ ctx: inout GraphicsContext, y: CGFloat, w: CGFloat, color: Color, width: CGFloat = 0.5, dash: [CGFloat] = []) {
        var p = Path()
        p.move(to: CGPoint(x: 0, y: y)); p.addLine(to: CGPoint(x: w, y: y))
        ctx.stroke(p, with: .color(color), style: StrokeStyle(lineWidth: width, dash: dash))
    }

    static func label(_ ctx: inout GraphicsContext, _ text: String, at p: CGPoint, anchor: UnitPoint) {
        ctx.draw(Text(text).font(.system(size: 11)).foregroundStyle(TZ.ink2), at: p, anchor: anchor)
    }
}

// MARK: - Olaylar: 30 günün kesinti çubukları

/// calBars: gün başına kesinti dakikası, logaritmik yükseklik (en az 4); kesintisiz gün 1,6 noktası.
/// Altta sol ilk gün, ortada 15. gün, sağda "bugün".
struct TZOutageBars: View {
    var minutes: [Double]
    var days: [Date]
    var accessibilityText: String
    private let h: CGFloat = 52

    var body: some View {
        Canvas { ctx, size in
            let n = max(1, minutes.count), w = size.width, cw = w / CGFloat(n)
            let mx = max(minutes.max() ?? 0, 1)
            for (i, v) in minutes.enumerated() {
                let x = CGFloat(i) * cw + cw / 2
                if v > 0 {
                    let bh = max(4, h * CGFloat(log10(1 + v) / log10(1 + mx)))
                    ctx.fill(Path(roundedRect: CGRect(x: x - cw * 0.32, y: h - bh, width: cw * 0.64, height: bh), cornerRadius: 2),
                             with: .color(TZ.down))
                } else {
                    ctx.fill(Path(ellipseIn: CGRect(x: x - 1.6, y: h - 3.6, width: 3.2, height: 3.2)), with: .color(TZ.ink3))
                }
            }
            let y = h + 10
            if let f = days.first { TZDraw.label(&ctx, f.formatted(.dateTime.day().month(.abbreviated)), at: CGPoint(x: 0, y: y), anchor: .leading) }
            if days.count > 15 { TZDraw.label(&ctx, days[days.count / 2].formatted(.dateTime.day().month(.abbreviated)), at: CGPoint(x: w / 2, y: y), anchor: .center) }
            TZDraw.label(&ctx, L("incidents.axisToday"), at: CGPoint(x: w, y: y), anchor: .trailing)
        }
        .frame(height: h + 16)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// durCap: 56x4 süre cetveli, 1 dk .. 1 gün logaritmik (en az %6); açık kesintide kırmızı, değilse ink3.
struct TZDurCap: View {
    var minutes: Double
    var open: Bool
    var body: some View {
        let f = max(0.06, min(1, log10(1 + max(0, minutes)) / log10(1441)))
        ZStack(alignment: .leading) {
            RoundedRectangle(cornerRadius: 2).fill(TZ.track)
            RoundedRectangle(cornerRadius: 2).fill(open ? TZ.down : TZ.ink3).frame(width: 56 * f)
        }
        .frame(width: 56, height: 4)
        .accessibilityHidden(true)
    }
}

// MARK: - Olay ayrıntısı: yanıt süresi penceresi

/// Olay penceresi (taslak S.incident): 0 ve 100/200 ms ızgara (sağda etiket), kesinti bandı (tam boy açık kırmızı +
/// altta 3 pt kırmızı), çizgi altı dolgu, bildirim işareti, altta başlangıç / olay başı / şimdi.
struct TZIncidentChart: View {
    struct Sample { var t: Int; var ms: Int?; var down: Bool }
    var samples: [Sample]
    var notifyAt: Int?
    var leftLabel: String
    var midLabel: String
    var rightLabel: String
    var accessibilityText: String
    private let h: CGFloat = 130, padT: CGFloat = 4, padB: CGFloat = 2

    /// 100, 200 ... ızgarası: en büyük değer 2,6 adımı aşmayacak şekilde.
    private var step: Double {
        let mx = Double(samples.compactMap(\.ms).max() ?? 100)
        for s in [10.0, 20, 50, 100, 200, 500, 1000, 2000, 5000, 10000] where s * 2.6 >= mx { return s }
        return (mx / 2.6).rounded(.up)
    }

    var body: some View {
        Canvas { ctx, size in
            let w = size.width, n = samples.count
            guard n > 1 else { return }
            let st = step, top = st * 2.6
            func X(_ i: Int) -> CGFloat { CGFloat(i) * w / CGFloat(n - 1) }
            func Y(_ v: Double) -> CGFloat { padT + (h - padT - padB) * CGFloat(1 - v / top) }
            let stepX = w / CGFloat(n - 1)
            for g in [0.0, st, st * 2] {
                TZDraw.hline(&ctx, y: Y(g), w: w, color: TZ.sep)
                if g > 0 { TZDraw.label(&ctx, "\(Int(g)) ms", at: CGPoint(x: w, y: Y(g) - 3), anchor: .bottomTrailing) }
            }
            var i = 0
            while i < n {
                if samples[i].down {
                    var j = i
                    while j + 1 < n && samples[j + 1].down { j += 1 }
                    let x1 = max(0, X(i) - stepX / 2), x2 = min(w, X(j) + stepX / 2)
                    ctx.fill(Path(CGRect(x: x1, y: padT, width: max(2, x2 - x1), height: h - padT - padB)), with: .color(TZ.downFill))
                    ctx.fill(Path(roundedRect: CGRect(x: x1, y: h - padB, width: max(3, x2 - x1), height: 3), cornerRadius: 1.5),
                             with: .color(TZ.down))
                    i = j + 1
                } else { i += 1 }
            }
            let segs = TZDraw.segments(samples.enumerated().map { k, s -> CGPoint? in
                (s.down || s.ms == nil) ? nil : CGPoint(x: X(k), y: Y(Double(s.ms ?? 0)))
            })
            for sg in segs where sg.count > 1 { ctx.fill(TZDraw.area(sg, base: h - padB), with: .color(TZ.fill)) }
            for sg in segs {
                ctx.stroke(TZDraw.line(sg), with: .color(TZ.line), style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
            }
            if let nt = notifyAt, let k = samples.firstIndex(where: { $0.t >= nt }) {
                let x = X(k)
                var p = Path()
                p.move(to: CGPoint(x: x, y: padT)); p.addLine(to: CGPoint(x: x, y: h - padB))
                ctx.stroke(p, with: .color(TZ.ink3), lineWidth: 1)
                let c = Path(ellipseIn: CGRect(x: x - 3, y: padT + 1 - 3, width: 6, height: 6))
                ctx.fill(c, with: .color(TZ.surface))
                ctx.stroke(c, with: .color(TZ.ink2), lineWidth: 1.5)
                TZDraw.label(&ctx, L("chart.notified"), at: CGPoint(x: x + 6, y: padT + 11), anchor: .bottomLeading)
            }
            let y = h + 9
            TZDraw.label(&ctx, leftLabel, at: CGPoint(x: 0, y: y), anchor: .leading)
            if let k = samples.firstIndex(where: \.down) {
                TZDraw.label(&ctx, midLabel, at: CGPoint(x: min(max(X(k), 24), w - 60), y: y), anchor: .center)
            }
            TZDraw.label(&ctx, rightLabel, at: CGPoint(x: w, y: y), anchor: .trailing)
        }
        .frame(height: h + 18)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

// MARK: - Sunucular: kıvılcım, doluluk ölçeği

/// Satırdaki son 1 saatin CPU çizgisi (0-100, dolgulu, çizgi 1,2).
struct TZSpark: View {
    var values: [Double]
    var height: CGFloat = 26
    var body: some View {
        Canvas { ctx, size in
            let n = values.count, w = size.width, h = size.height, padT: CGFloat = 2, padB: CGFloat = 1
            guard n > 1 else { return }
            let pts: [CGPoint?] = values.enumerated().map { i, v -> CGPoint? in
                CGPoint(x: CGFloat(i) * w / CGFloat(n - 1), y: padT + (h - padT - padB) * CGFloat(1 - min(max(v, 0), 100) / 100))
            }
            for sg in TZDraw.segments(pts) {
                ctx.fill(TZDraw.area(sg, base: h - padB), with: .color(TZ.fill))
                ctx.stroke(TZDraw.line(sg), with: .color(TZ.line), style: StrokeStyle(lineWidth: 1.2, lineCap: .round, lineJoin: .round))
            }
        }
        .frame(height: height)
        .accessibilityHidden(true)
    }
}

/// meter: 4 pt iz, doluluk çizgi renginde %55 (eşik aşılınca kehribar), eşikte 1,5x10 çentik.
struct TZMeter: View {
    var pct: Double
    var threshold: Double?
    /// nil: bulunduğu sütunu doldurur (iPad, geniş ekran).
    var width: CGFloat? = 74
    var body: some View {
        Canvas { ctx, size in
            let w = size.width
            let over = threshold.map { pct >= $0 } ?? false
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: 3, width: w, height: 4), cornerRadius: 2), with: .color(TZ.track))
            let fw = w * CGFloat(min(max(pct, 0), 100) / 100)
            if fw > 0 {
                ctx.fill(Path(roundedRect: CGRect(x: 0, y: 3, width: fw, height: 4), cornerRadius: 2),
                         with: .color(over ? TZ.warn : TZ.line.opacity(0.55)))
            }
            if let t = threshold {
                ctx.fill(Path(CGRect(x: w * CGFloat(t / 100) - 0.75, y: 0, width: 1.5, height: 10)), with: .color(TZ.ink2))
            }
        }
        .frame(width: width, height: 10)
        .frame(maxWidth: width == nil ? .infinity : nil)
        .accessibilityHidden(true)
    }
}

// MARK: - Sunucu ayrıntısı: eşikli küçük grafik, disk tahmini

/// mini: 0-100, 0 ızgarası, kesikli eşik (kehribar 1, 3 3), eşik üstü açık kehribar dolgu, çizgi altı dolgu, çizgi 1,3.
/// Değerler hep eşiğin dibindeyse (disk %91, eşik %90) eksen yakınlaşır ve alt sınır yazılır; yoksa iki çizgi üst üste biner.
struct TZMiniChart: View {
    var values: [Double?]
    var threshold: Double?
    var accessibilityText: String
    private let h: CGFloat = 46, padT: CGFloat = 2, padB: CGFloat = 1

    /// Eksenin alt sınırı: bütün değerler eşiğe en çok 10 puan uzaksa eşiğin en az 5 puan altındaki onluk, yoksa 0.
    static func lowerBound(_ values: [Double?], threshold: Double?) -> Double {
        let v = values.compactMap { $0 }
        guard let t = threshold, let lo = v.min(), let hi = v.max(), lo >= t - 10, hi <= 100 else { return 0 }
        return max(0, ((min(lo, t) - 5) / 10).rounded(.down) * 10)
    }

    var body: some View {
        Canvas { ctx, size in
            let n = values.count, w = size.width
            guard n > 1 else { return }
            let lo = Self.lowerBound(values, threshold: threshold)
            func X(_ i: Int) -> CGFloat { CGFloat(i) * w / CGFloat(n - 1) }
            func Y(_ v: Double) -> CGFloat { padT + (h - padT - padB) * CGFloat(1 - (min(max(v, lo), 100) - lo) / (100 - lo)) }
            let stepX = w / CGFloat(n - 1)
            TZDraw.hline(&ctx, y: Y(lo), w: w, color: TZ.sep)
            if let t = threshold {
                for (i, v) in values.enumerated() {
                    if let v, v > t {
                        ctx.fill(Path(CGRect(x: X(i) - stepX / 2, y: Y(v), width: stepX + 0.3, height: Y(t) - Y(v))), with: .color(TZ.warnFill))
                    }
                }
            }
            let segs = TZDraw.segments(values.enumerated().map { i, v -> CGPoint? in v.map { CGPoint(x: X(i), y: Y($0)) } })
            for sg in segs where sg.count > 1 { ctx.fill(TZDraw.area(sg, base: h - padB), with: .color(TZ.fill)) }
            if let t = threshold { TZDraw.hline(&ctx, y: Y(t), w: w, color: TZ.warn, width: 1, dash: [3, 3]) }
            for sg in segs {
                ctx.stroke(TZDraw.line(sg), with: .color(TZ.line), style: StrokeStyle(lineWidth: 1.3, lineCap: .round, lineJoin: .round))
            }
            if lo > 0 { TZDraw.label(&ctx, L("fmt.percent", Int(lo)), at: CGPoint(x: 4, y: Y(lo) - 2), anchor: .bottomLeading) }
        }
        .frame(height: h)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// Disk tahmini (taslak S.server): geçmiş doluluk (dolgulu), alt ızgara ve %100 çizgisi, kesikli eşik,
/// son noktadan dolma anına kesikli kehribar çizgi + 3,5 nokta. Altta ilk gün, "bugün", eksen sonu (dolma + 1 gün).
struct TZForecastChart: View {
    var past: [ValuePoint]
    var fullAt: Date?
    var threshold: Double?
    var accessibilityText: String
    /// padT: üstteki "%100" etiketi çizim alanının içinde kalsın (kesilmesin).
    private let h: CGFloat = 96, padT: CGFloat = 16, padB: CGFloat = 2

    private var lower: Double {
        let lo = min(past.map(\.value).min() ?? 70, threshold ?? 100)
        return min(70, max(0, (lo / 10).rounded(.down) * 10))
    }

    var body: some View {
        Canvas { ctx, size in
            guard let first = past.first, let last = past.last, past.count > 1 else { return }
            let w = size.width, lo = lower, hi = 102.0
            let t0 = first.date.timeIntervalSince1970
            let end = (fullAt ?? last.date).addingTimeInterval(86400).timeIntervalSince1970
            let span = max(end - t0, 1)
            func X(_ d: Date) -> CGFloat { w * CGFloat((d.timeIntervalSince1970 - t0) / span) }
            func Y(_ v: Double) -> CGFloat { padT + (h - padT - padB) * CGFloat(1 - (v - lo) / (hi - lo)) }
            TZDraw.hline(&ctx, y: Y(lo), w: w, color: TZ.sep)
            TZDraw.hline(&ctx, y: Y(100), w: w, color: TZ.sep)
            TZDraw.label(&ctx, L("fmt.percent", 100), at: CGPoint(x: w, y: Y(100) - 3), anchor: .bottomTrailing)
            let pts = past.map { CGPoint(x: X($0.date), y: Y($0.value)) }
            ctx.fill(TZDraw.area(pts, base: h - padB), with: .color(TZ.fill))
            if let t = threshold { TZDraw.hline(&ctx, y: Y(t), w: w, color: TZ.warn, width: 1, dash: [3, 3]) }
            ctx.stroke(TZDraw.line(pts), with: .color(TZ.line), style: StrokeStyle(lineWidth: 1.4, lineCap: .round, lineJoin: .round))
            if let fullAt {
                let a = CGPoint(x: X(last.date), y: Y(last.value)), b = CGPoint(x: X(fullAt), y: Y(100))
                var p = Path()
                p.move(to: a); p.addLine(to: b)
                ctx.stroke(p, with: .color(TZ.warn), style: StrokeStyle(lineWidth: 1.6, dash: [4, 3]))
                ctx.fill(Path(ellipseIn: CGRect(x: b.x - 3.5, y: b.y - 3.5, width: 7, height: 7)), with: .color(TZ.warn))
            }
            let y = h + 9
            TZDraw.label(&ctx, first.date.formatted(.dateTime.day().month(.abbreviated)), at: CGPoint(x: 0, y: y), anchor: .leading)
            if fullAt != nil {
                TZDraw.label(&ctx, L("incidents.axisToday"), at: CGPoint(x: X(last.date), y: y), anchor: .center)
            }
            TZDraw.label(&ctx, Date(timeIntervalSince1970: end).formatted(.dateTime.day().month(.abbreviated)),
                         at: CGPoint(x: w, y: y), anchor: .trailing)
        }
        .frame(height: h + 18)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}
