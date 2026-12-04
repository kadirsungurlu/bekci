import Charts
import SwiftUI

// Olaylar ve sunucu ekranlarının Swift Charts grafikleri (MOBIL-TASARIM-2 6.2):
// 30 günün kesinti çubukları (logaritmik), eşikli küçük çoklu grafik, disk tahmin çizgisi.

struct ValuePoint: Identifiable, Equatable {
    var date: Date
    var value: Double
    var id: Date { date }
}

/// Olaylar üstü: son 30 günün kesinti dakikası, logaritmik y. Kesintisiz gün küçük nokta.
struct OutageBars: View {
    /// Eskiden yeniye 30 gün, dakika.
    var minutes: [Double]
    var days: [Date]
    var accessibilityText: String

    private var top: Double { max(minutes.max() ?? 1, 10) * 1.15 + 1 }

    var body: some View {
        let items = zip(days, minutes).map { ValuePoint(date: $0.0, value: $0.1) }
        Chart {
            ForEach(items) { it in
                if it.value > 0 {
                    BarMark(x: .value("gün", it.date, unit: .day), yStart: .value("dk", 1), yEnd: .value("dk", it.value + 1.6), width: .ratio(0.64))
                        .foregroundStyle(Theme.down)
                        .cornerRadius(2)
                } else {
                    PointMark(x: .value("gün", it.date, unit: .day), y: .value("dk", 1.1))
                        .symbolSize(8)
                        .foregroundStyle(Color.secondary.opacity(0.6))
                }
            }
        }
        .chartYScale(domain: 1...top, type: .log)
        .chartYAxis(.hidden)
        .chartXAxis {
            AxisMarks(values: axisDates) { v in
                AxisValueLabel(anchor: anchor(v.index)) {
                    if let d = v.as(Date.self) {
                        Text(v.index == 2 ? L("day.today") : d.formatted(.dateTime.day().month(.abbreviated)))
                            .font(.caption2)
                    }
                }
            }
        }
        .frame(height: 68)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
        .accessibilityChartDescriptor(self)
    }

    private var axisDates: [Date] {
        guard let f = days.first, let l = days.last else { return [] }
        return [f, days[days.count / 2], l]
    }

    private func anchor(_ i: Int) -> UnitPoint {
        i == 0 ? .topLeading : i == 2 ? .topTrailing : .top
    }
}

extension OutageBars: AXChartDescriptorRepresentable {
    func makeChartDescriptor() -> AXChartDescriptor {
        let names = days.map { $0.formatted(.dateTime.day().month(.abbreviated)) }
        let x = AXCategoricalDataAxisDescriptor(title: L("chart.day"), categoryOrder: names)
        let y = AXNumericDataAxisDescriptor(title: L("chart.outageMinutes"), range: 0...top, gridlinePositions: []) { v in
            L("dur.minutes", Int(v))
        }
        let s = AXDataSeriesDescriptor(name: L("chart.outageMinutes"), isContinuous: false,
                                       dataPoints: zip(names, minutes).map { AXDataPoint(x: $0.0, y: $0.1) })
        return AXChartDescriptor(title: L("chart.outageMinutes"), summary: accessibilityText, xAxis: x, yAxis: y,
                                 additionalAxes: [], series: [s])
    }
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

/// Disk dolma tahmini: geçmiş doluluk + kesikli tahmin çizgisi %100'e, %100 noktasında işaret.
struct ForecastChart: View {
    var past: [ValuePoint]
    var fullAt: Date?
    var threshold: Double?
    var accessibilityText: String

    private var lower: Double {
        let lo = min(past.map(\.value).min() ?? 70, threshold ?? 100)
        return max(0, (lo / 10).rounded(.down) * 10 - 5)
    }

    var body: some View {
        let last = past.last
        Chart {
            if let t = threshold {
                RuleMark(y: .value("eşik", t))
                    .foregroundStyle(Theme.degraded.opacity(0.7))
                    .lineStyle(StrokeStyle(lineWidth: 1, dash: [3, 3]))
            }
            RuleMark(y: .value("dolu", 100))
                .foregroundStyle(Theme.track)
                .lineStyle(StrokeStyle(lineWidth: 0.8))
                .annotation(position: .top, alignment: .leading, spacing: 1) {
                    Text(L("fmt.percent", 100)).font(.caption2).foregroundStyle(.secondary)
                }
            ForEach(past) { p in
                LineMark(x: .value("t", p.date), y: .value("%", p.value), series: .value("s", "past"))
                    .foregroundStyle(Theme.line)
                    .lineStyle(StrokeStyle(lineWidth: 1.4, lineCap: .round))
            }
            if let last, let fullAt {
                LineMark(x: .value("t", last.date), y: .value("%", last.value), series: .value("s", "fc"))
                    .foregroundStyle(Theme.degraded)
                    .lineStyle(StrokeStyle(lineWidth: 1.6, dash: [4, 3]))
                LineMark(x: .value("t", fullAt), y: .value("%", 100), series: .value("s", "fc"))
                    .foregroundStyle(Theme.degraded)
                    .lineStyle(StrokeStyle(lineWidth: 1.6, dash: [4, 3]))
                PointMark(x: .value("t", fullAt), y: .value("%", 100))
                    .foregroundStyle(Theme.degraded)
                    .symbolSize(40)
            }
        }
        .chartYScale(domain: lower...102)
        .chartYAxis(.hidden)
        .chartXAxis {
            AxisMarks(values: .automatic(desiredCount: 3)) { v in
                AxisValueLabel(anchor: .topTrailing) {
                    if let d = v.as(Date.self) { Text(d.formatted(.dateTime.day().month(.abbreviated))).font(.caption2) }
                }
            }
        }
        .frame(height: 110)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}
