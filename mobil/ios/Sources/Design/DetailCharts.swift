import Charts
import SwiftUI

// İzleyici ayrıntısının grafikleri (taslak lineChart ve hypno, Canvas ile birebir):
// gezinilebilir yanıt süresi grafiği ve son 7 günün durum basamağı.
// Her grafik AXChartDescriptor ile VoiceOver "Ses grafiği" verir.

struct ResponsePoint: Identifiable, Equatable {
    var id: Int
    var date: Date
    var ms: Int?
    var down: Bool
    /// Kesintisiz parça numarası: ölçümsüz noktada çizgi kopar.
    var segment: Int = 0
}

struct DownBand: Identifiable, Equatable {
    var id: Int
    var start: Date
    var end: Date
}

struct ChartEventMark: Identifiable, Equatable {
    var id: Int
    var date: Date
    var label: String
}

struct ResponseChart: View {
    var points: [ResponsePoint]
    var bands: [DownBand]
    var p95: Int?
    var p95Label: String?
    /// Saat (24 saat) ya da gün (7/30 gün) biçimi.
    var hourly: Bool
    var accessibilityText: String
    /// Dikey işaretler (olay penceresi: bildirim anı).
    var marks: [ChartEventMark] = []
    /// Toplam yükseklik: üstte 30 pt balon payı, altta 18 pt saat etiketleri.
    var height: CGFloat = 180
    /// "Şimdi" karşılaştırmasının saati; örnek panel taslağın sabit saatini verir.
    var now: Date = .now
    /// Açılışta seçili nokta (points dizinindeki sıra); nil ise seçim yok.
    var initialSelection: Int? = nil

    @State private var selected: Int?
    @State private var touched = false

    private static let topInset: CGFloat = 34
    private static let bottomInset: CGFloat = 18

    private var values: [Int] { points.compactMap(\.ms) }

    /// Taslak lineChart: en yüksek değerin yaklaşık 1,12 katı, 50'ye yuvarlı (980 ms -> 1100).
    var yMax: Int {
        let top = max(values.max() ?? 0, p95 ?? 0, 100)
        let v = Int((Double(top) * 1.12 / 50).rounded(.up)) * 50
        return max(v, 100)
    }

    static func step(for top: Int) -> Int {
        switch top {
        case ..<250: return 50
        case ..<600: return 100
        case ..<1500: return 250
        case ..<4000: return 500
        default: return 2000
        }
    }

    private var ticks: [Int] {
        let step = Self.step(for: yMax) * 2
        return Array(stride(from: 0, through: yMax, by: step))
    }

    static func msLabel(_ v: Int) -> String {
        v >= 1000 && v % 1000 == 0 ? L("chart.sec", v / 1000) : L("monitors.ms", v)
    }

    private func stamp(_ d: Date) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate(hourly ? "HHmm" : "dMMMHHmm")
        return f.string(from: d)
    }

    private var range: (Date, Date) {
        let s = points.first?.date ?? .now
        let e = points.last?.date ?? s
        return (s, e > s ? e : s.addingTimeInterval(1))
    }

    /// x etiketleri: başlangıç (saate yuvarlı), üçte birlik iki ara nokta, son ("şimdi" ya da tarih).
    private var xLabels: [(Date, String)] {
        let (s, e) = range
        let span = e.timeIntervalSince(s)
        guard span > 0, points.count > 1 else { return [] }
        let cal = Calendar.current
        func fmt(_ d: Date) -> String {
            hourly ? d.formatted(.dateTime.hour(.twoDigits(amPM: .omitted)).minute(.twoDigits))
                   : d.formatted(.dateTime.day().month(.abbreviated))
        }
        let unit: TimeInterval = hourly ? 3600 : 86400
        let step = max(unit, (span / 3 / unit).rounded() * unit)
        let first = hourly ? (cal.dateInterval(of: .hour, for: s)?.start ?? s) : cal.startOfDay(for: s)
        var out: [(Date, String)] = [(s, fmt(first))]
        for i in 1...2 {
            let d = first.addingTimeInterval(step * Double(i))
            if d < e.addingTimeInterval(-span * 0.12) { out.append((d, fmt(d))) }
        }
        let last = abs(e.timeIntervalSince(now)) < 2 * 3600 ? (hourly ? L("chart.now") : L("day.today").lowercased()) : fmt(e)
        out.append((e, last))
        return out
    }

    private func xPos(_ d: Date, _ w: CGFloat) -> CGFloat {
        let (s, e) = range
        return CGFloat(d.timeIntervalSince(s) / e.timeIntervalSince(s)) * w
    }

    private func nearest(_ x: CGFloat, _ w: CGFloat) -> Int? {
        var best: Int?, dist = CGFloat.infinity
        for (i, p) in points.enumerated() where p.ms != nil {
            let d = abs(xPos(p.date, w) - x)
            if d < dist { dist = d; best = i }
        }
        return best
    }

    var body: some View {
        let top = Double(yMax)
        let sel = touched ? selected : (selected ?? initialSelection)
        Canvas { ctx, size in
            let w = size.width
            let y0 = Self.topInset, ph = size.height - Self.topInset - Self.bottomInset
            func y(_ v: Double) -> CGFloat { y0 + ph - CGFloat(min(v, top) / top) * ph }
            // Izgara: çizgi + üstünde sağda etiket.
            for t in ticks {
                var g = Path(); g.move(to: CGPoint(x: 0, y: y(Double(t)))); g.addLine(to: CGPoint(x: w, y: y(Double(t))))
                ctx.stroke(g, with: .color(TK.track), lineWidth: 0.5)
                if t > 0 {
                    ctx.draw(Text(Self.msLabel(t)).font(.system(size: 11)).foregroundStyle(TK.ink2),
                             at: CGPoint(x: w, y: y(Double(t)) - 3), anchor: .bottomTrailing)
                }
            }
            // Kesinti bandı: tam yükseklik + altta 3 pt kırmızı.
            for b in bands {
                let x0 = max(0, xPos(b.start, w)), x1 = min(w, max(xPos(b.end, w), x0 + 2))
                ctx.fill(Path(CGRect(x: x0, y: y0, width: x1 - x0, height: ph)), with: .color(TK.downFill))
                ctx.fill(Path(CGRect(x: x0, y: y0 + ph - 3, width: x1 - x0, height: 3)), with: .color(Theme.down))
            }
            // p95 referansı: kesikli, etiketi solda üstünde.
            if let p95 {
                var r = Path(); r.move(to: CGPoint(x: 0, y: y(Double(p95)))); r.addLine(to: CGPoint(x: w, y: y(Double(p95))))
                ctx.stroke(r, with: .color(TK.ink3), style: StrokeStyle(lineWidth: 1, dash: [2, 3]))
                if let p95Label {
                    ctx.draw(Text(p95Label).font(.system(size: 11)).foregroundStyle(TK.ink2),
                             at: CGPoint(x: 0, y: y(Double(p95)) - 3), anchor: .bottomLeading)
                }
            }
            // Çizgi + dolgu: ölçümsüz noktada kopar, doğrusal.
            var segs: [[CGPoint]] = [], cur: [CGPoint] = [], lastSeg: Int?
            for p in points {
                guard let ms = p.ms else { if !cur.isEmpty { segs.append(cur); cur = [] }; continue }
                if let ls = lastSeg, ls != p.segment, !cur.isEmpty { segs.append(cur); cur = [] }
                cur.append(CGPoint(x: xPos(p.date, w), y: y(Double(ms))))
                lastSeg = p.segment
            }
            if !cur.isEmpty { segs.append(cur) }
            for sg in segs {
                var line = Path(); line.addLines(sg)
                if sg.count > 1 {
                    var area = line
                    area.addLine(to: CGPoint(x: sg[sg.count - 1].x, y: y0 + ph))
                    area.addLine(to: CGPoint(x: sg[0].x, y: y0 + ph))
                    area.closeSubpath()
                    ctx.fill(area, with: .color(TK.fill))
                }
                ctx.stroke(line, with: .color(TK.line), style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
            }
            for m in marks {
                let x = xPos(m.date, w)
                var r = Path(); r.move(to: CGPoint(x: x, y: y0)); r.addLine(to: CGPoint(x: x, y: y0 + ph))
                ctx.stroke(r, with: .color(TK.ink2), style: StrokeStyle(lineWidth: 1, dash: [2, 3]))
                ctx.draw(Text(m.label).font(.system(size: 11)).foregroundStyle(TK.ink2),
                         at: CGPoint(x: min(x + 3, w - 40), y: y0), anchor: .topLeading)
            }
            // x etiketleri.
            let labels = xLabels
            for (i, l) in labels.enumerated() {
                let anchor: UnitPoint = i == 0 ? .topLeading : (i == labels.count - 1 ? .topTrailing : .top)
                ctx.draw(Text(l.1).font(.system(size: 11)).foregroundStyle(TK.ink2),
                         at: CGPoint(x: i == 0 ? 0 : (i == labels.count - 1 ? w : xPos(l.0, w)), y: y0 + ph + 5), anchor: anchor)
            }
            // Seçim: dikey çizgi, nokta, balon.
            if let i = sel, points.indices.contains(i), let ms = points[i].ms {
                let x = xPos(points[i].date, w), py = y(Double(ms))
                var v = Path(); v.move(to: CGPoint(x: x, y: y0)); v.addLine(to: CGPoint(x: x, y: y0 + ph))
                ctx.stroke(v, with: .color(TK.ink2), lineWidth: 1)
                let dot = CGRect(x: x - 4.5, y: py - 4.5, width: 9, height: 9)
                ctx.fill(Path(ellipseIn: dot), with: .color(Theme.ink))
                ctx.stroke(Path(ellipseIn: dot), with: .color(TK.surface), lineWidth: 2)
                let txt = ctx.resolve(Text("\(stamp(points[i].date)), \(Self.msLabel(ms))")
                    .font(.system(size: 12, weight: .semibold)).monospacedDigit().foregroundStyle(TK.surface))
                let ts = txt.measure(in: CGSize(width: w, height: 24))
                let bw = ts.width + 16
                let bx = min(max(x - bw / 2, 0), w - bw)
                ctx.fill(Path(roundedRect: CGRect(x: bx, y: y0 - 30, width: bw, height: 24), cornerRadius: 7), with: .color(Theme.ink))
                ctx.draw(txt, at: CGPoint(x: bx + bw / 2, y: y0 - 18), anchor: .center)
            }
        }
        .frame(height: height)
        .contentShape(Rectangle())
        .simultaneousGesture(
            DragGesture(minimumDistance: 0)
                .onChanged { g in
                    touched = true
                    selected = nearest(g.location.x, chartWidth)
                }
        )
        .onGeometryChange(for: CGFloat.self) { $0.size.width } action: { chartWidth = $0 }
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
        .accessibilityChartDescriptor(self)
    }

    @State private var chartWidth: CGFloat = 320
}

extension ResponseChart: AXChartDescriptorRepresentable {
    func makeChartDescriptor() -> AXChartDescriptor {
        let start = points.first?.date.timeIntervalSince1970 ?? 0
        let end = max(points.last?.date.timeIntervalSince1970 ?? 1, start + 1)
        let x = AXNumericDataAxisDescriptor(title: L("chart.time"), range: start...end, gridlinePositions: []) { v in
            stamp(Date(timeIntervalSince1970: v))
        }
        let y = AXNumericDataAxisDescriptor(title: L("chart.response"), range: 0...Double(yMax), gridlinePositions: []) { v in
            L("monitors.ms", Int(v))
        }
        let series = AXDataSeriesDescriptor(name: L("chart.response"), isContinuous: true,
                                            dataPoints: points.compactMap { p in
                                                p.ms.map { AXDataPoint(x: p.date.timeIntervalSince1970, y: Double($0)) }
                                            })
        return AXChartDescriptor(title: L("chart.response"), summary: accessibilityText, xAxis: x, yAxis: y,
                                 additionalAxes: [], series: [series])
    }
}

/// Durum basamağı: her dilim üç satırdan birinde (sorunsuz, kesintili saat, kesik).
struct StepSlot: Identifiable, Equatable {
    var id: Int
    var start: Date
    var end: Date
    /// 0 sorunsuz, 1 kesintili saat, 2 kesik, -1 veri yok.
    var level: Int
}

struct StatusSteps: View {
    var slots: [StepSlot]
    var accessibilityText: String

    static var labels: [String] { [L("steps.ok"), L("steps.partial"), L("steps.down")] }

    private static func color(_ level: Int) -> Color {
        switch level {
        case 0: return TK.line.opacity(0.32)
        case 1: return Theme.degraded
        default: return Theme.down
        }
    }

    /// Ardışık aynı düzeydeki dilimler tek blok.
    private var runs: [StepSlot] {
        var out: [StepSlot] = []
        for s in slots where s.level >= 0 {
            if var last = out.last, last.level == s.level, last.end == s.start {
                last.end = s.end
                out[out.count - 1] = last
            } else {
                out.append(StepSlot(id: s.id, start: s.start, end: s.end, level: s.level))
            }
        }
        return out
    }

    /// Etiket sütunu genişliği (taslak hypno: 74 pt).
    static let labelColumn: CGFloat = 74

    var body: some View {
        let list = runs
        let labels = Self.labels
        let start = slots.first?.start ?? .now
        let end = max(slots.last?.end ?? .now, start.addingTimeInterval(1))
        Canvas { ctx, size in
            let lc = Self.labelColumn
            let w = size.width - lc
            let rh = size.height / 3
            func x(_ d: Date) -> CGFloat { lc + CGFloat(d.timeIntervalSince(start) / end.timeIntervalSince(start)) * w }
            // Taslak hypno: her satırın ortasında 1 pt taban çizgisi (--track), etiket 11 pt.
            for r in 0..<3 {
                let y = rh * (CGFloat(r) + 0.5)
                ctx.draw(Text(labels[r]).font(.system(size: 11)).foregroundStyle(TK.ink2),
                         at: CGPoint(x: 0, y: y), anchor: .leading)
                var base = Path(); base.move(to: CGPoint(x: lc, y: y)); base.addLine(to: CGPoint(x: size.width, y: y))
                ctx.stroke(base, with: .color(TK.track), lineWidth: 1)
            }
            for (i, s) in list.enumerated() {
                let cy = rh * (CGFloat(s.level) + 0.5)
                if i > 0, list[i - 1].end == s.start {
                    let py = rh * (CGFloat(list[i - 1].level) + 0.5)
                    var v = Path(); v.move(to: CGPoint(x: x(s.start), y: py)); v.addLine(to: CGPoint(x: x(s.start), y: cy))
                    ctx.stroke(v, with: .color(TK.ink3), lineWidth: 1)
                }
                let bh = rh * 0.56
                let r = CGRect(x: x(s.start), y: cy - bh / 2, width: max(2, x(s.end) - x(s.start)), height: bh)
                ctx.fill(Path(roundedRect: r, cornerRadius: 2), with: .color(Self.color(s.level)))
            }
        }
        .frame(height: 72)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
        .accessibilityChartDescriptor(self)
    }
}

extension StatusSteps: AXChartDescriptorRepresentable {
    func makeChartDescriptor() -> AXChartDescriptor {
        let labels = Self.labels
        let start = slots.first?.start.timeIntervalSince1970 ?? 0
        let end = max(slots.last?.end.timeIntervalSince1970 ?? 1, start + 1)
        let x = AXNumericDataAxisDescriptor(title: L("chart.time"), range: start...end, gridlinePositions: []) { v in
            Date(timeIntervalSince1970: v).formatted(.dateTime.day().month(.abbreviated).hour())
        }
        let y = AXNumericDataAxisDescriptor(title: L("chart.state"), range: 0...2, gridlinePositions: []) { v in
            labels[max(0, min(2, Int(v.rounded())))]
        }
        let series = AXDataSeriesDescriptor(name: L("chart.state"), isContinuous: false,
                                            dataPoints: slots.filter { $0.level >= 0 }.map {
                                                AXDataPoint(x: $0.start.timeIntervalSince1970, y: Double($0.level))
                                            })
        return AXChartDescriptor(title: L("steps.title"), summary: accessibilityText, xAxis: x, yAxis: y,
                                 additionalAxes: [], series: [series])
    }
}
