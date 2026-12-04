import Charts
import SwiftUI

// İzleyici ayrıntısının Swift Charts grafikleri (MOBIL-TASARIM-2 6.2):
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
    var height: CGFloat = 180

    @State private var selected: Date?

    private var values: [Int] { points.compactMap(\.ms) }

    var yMax: Int {
        let top = max(values.max() ?? 0, p95 ?? 0, 100)
        let step = Self.step(for: top)
        return (top * 11 / 10 / step + 1) * step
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

    private var selectedPoint: ResponsePoint? {
        guard let selected else { return nil }
        return points.filter { $0.ms != nil }.min { abs($0.date.timeIntervalSince(selected)) < abs($1.date.timeIntervalSince(selected)) }
    }

    private func stamp(_ d: Date) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate(hourly ? "HHmm" : "dMMMHHmm")
        return f.string(from: d)
    }

    var body: some View {
        let top = yMax
        Chart {
            ForEach(bands) { b in
                RectangleMark(xStart: .value("t", b.start), xEnd: .value("t", b.end),
                              yStart: .value("ms", 0), yEnd: .value("ms", top))
                    .foregroundStyle(Theme.down.opacity(0.14))
            }
            ForEach(points.filter { $0.ms != nil }) { p in
                AreaMark(x: .value("t", p.date), y: .value("ms", p.ms ?? 0), series: .value("seg", p.segment))
                    .foregroundStyle(Theme.lineFill)
                    .interpolationMethod(.monotone)
                LineMark(x: .value("t", p.date), y: .value("ms", p.ms ?? 0), series: .value("seg", p.segment))
                    .foregroundStyle(Theme.line)
                    .lineStyle(StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
                    .interpolationMethod(.monotone)
            }
            if let p95 {
                RuleMark(y: .value("p95", p95))
                    .foregroundStyle(Color.secondary)
                    .lineStyle(StrokeStyle(lineWidth: 1, dash: [4, 3]))
                    .annotation(position: .top, alignment: .trailing, spacing: 2) {
                        if let p95Label {
                            Text(p95Label).font(.caption2).foregroundStyle(.secondary)
                        }
                    }
            }
            ForEach(marks) { m in
                RuleMark(x: .value("t", m.date))
                    .foregroundStyle(Color.secondary)
                    .lineStyle(StrokeStyle(lineWidth: 1, dash: [2, 3]))
                    .annotation(position: .top, alignment: .leading, spacing: 2,
                                overflowResolution: .init(x: .fit(to: .chart), y: .disabled)) {
                        Text(m.label).font(.caption2).foregroundStyle(.secondary)
                    }
            }
            if let s = selectedPoint, let ms = s.ms {
                RuleMark(x: .value("t", s.date))
                    .foregroundStyle(Theme.ink.opacity(0.35))
                    .lineStyle(StrokeStyle(lineWidth: 1))
                    .annotation(position: .top, spacing: 4,
                                overflowResolution: .init(x: .fit(to: .chart), y: .disabled)) {
                        Text("\(stamp(s.date)), \(Self.msLabel(ms))")
                            .font(.caption.weight(.semibold).monospacedDigit())
                            .foregroundStyle(Theme.inkOnFill)
                            .padding(.horizontal, 8)
                            .padding(.vertical, 4)
                            .background(Theme.ink, in: Capsule())
                    }
                PointMark(x: .value("t", s.date), y: .value("ms", ms))
                    .foregroundStyle(Theme.ink)
                    .symbolSize(28)
            }
        }
        .chartYScale(domain: 0...top)
        .chartXSelection(value: $selected)
        .chartYAxis {
            AxisMarks(position: .trailing, values: ticks) { v in
                AxisGridLine(stroke: StrokeStyle(lineWidth: 0.5)).foregroundStyle(Theme.track)
                AxisValueLabel {
                    if let n = v.as(Int.self), n > 0 { Text(Self.msLabel(n)).font(.caption2) }
                }
            }
        }
        .chartXAxis {
            AxisMarks(values: .automatic(desiredCount: 4)) { v in
                // Etiket çentiğin soluna: en sağdaki saat kenarda kesilmesin ("4..." FABLE 5).
                AxisValueLabel(anchor: .topTrailing) {
                    if let d = v.as(Date.self) {
                        Text(hourly ? d.formatted(date: .omitted, time: .shortened) : d.formatted(.dateTime.day().month(.abbreviated)))
                            .font(.caption2)
                    }
                }
            }
        }
        .frame(height: height)
        .accessibilityLabel(accessibilityText)
        .accessibilityChartDescriptor(self)
    }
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
        case 0: return Theme.line.opacity(0.32)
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

    var body: some View {
        let list = runs
        let labels = Self.labels
        Chart {
            ForEach(0..<3, id: \.self) { r in
                RuleMark(y: .value("lv", Double(2 - r)))
                    .foregroundStyle(Theme.track)
                    .lineStyle(StrokeStyle(lineWidth: 1))
            }
            ForEach(Array(list.enumerated()), id: \.element.id) { i, s in
                let y = Double(2 - s.level)
                if i > 0, list[i - 1].end == s.start {
                    RuleMark(x: .value("t", s.start), yStart: .value("lv", Double(2 - list[i - 1].level)), yEnd: .value("lv", y))
                        .foregroundStyle(Color.secondary.opacity(0.5))
                        .lineStyle(StrokeStyle(lineWidth: 1))
                }
                RectangleMark(xStart: .value("t", s.start), xEnd: .value("t", s.end),
                              yStart: .value("lv", y - 0.28), yEnd: .value("lv", y + 0.28))
                    .foregroundStyle(Self.color(s.level))
                    .cornerRadius(2)
            }
        }
        .chartYScale(domain: -0.5...2.5)
        .chartXScale(domain: (slots.first?.start ?? .now)...(slots.last?.end ?? .now))
        .chartXAxis(.hidden)
        .chartYAxis {
            AxisMarks(position: .leading, values: [0.0, 1.0, 2.0]) { v in
                AxisValueLabel {
                    if let n = v.as(Double.self) {
                        Text(labels[max(0, min(2, 2 - Int(n.rounded())))]).font(.caption2).foregroundStyle(.secondary)
                    }
                }
            }
        }
        .frame(height: 78)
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
