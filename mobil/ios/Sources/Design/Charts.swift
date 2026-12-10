import SwiftUI

// Küçük grafik ailesi (MOBIL-TASARIM-2 6.2). Yeşil yalnız kadranda; çizgiler mürekkep renginde.
// Her grafik tek erişilebilirlik öğesidir ve cümleyle okunur.

// MARK: Nöbet kadranı

/// Halka dilimi: iç ve dış yarıçap kutu kenarının yarısına oranla (0-1), açı derece (0 = tepe, saat yönü).
struct ArcSlice: Shape {
    var inner: CGFloat
    var outer: CGFloat
    var start: Double
    var end: Double

    func path(in rect: CGRect) -> Path {
        let r = min(rect.width, rect.height) / 2
        let c = CGPoint(x: rect.midX, y: rect.midY)
        let a1 = Angle.degrees(start - 90), a2 = Angle.degrees(end - 90)
        var p = Path()
        p.addArc(center: c, radius: r * outer, startAngle: a1, endAngle: a2, clockwise: false)
        p.addArc(center: c, radius: r * inner, startAngle: a2, endAngle: a1, clockwise: true)
        p.closeSubpath()
        return p
    }
}

/// Dış halka 30 gün (30 dilim), orta halka 24 saat (24 dilim), merkez daire şu an.
/// Dilim: 0 temiz (yeşil, opaklıkla), 1 kısmi, 2 kesinti, -1 veri yok.
/// Canvas yerine Shape dilimleri: değer değişince dilim rengi 0,25 sn'de geçer (Hareketi azalt açıkken anında).
struct WatchDial: View {
    var d30: [Int]
    var h24: [Int]
    var nowDown: Bool
    var size: CGFloat
    var centerText: String? = nil
    var accessibilityText: String

    @Environment(\.accessibilityReduceMotion) private var reduceMotion

    private var big: Bool { size > 120 }

    var body: some View {
        ZStack {
            ring(d30, inner: 20.9 / 30, outer: 1, okOpacity: 0.26, gap: big ? 1.6 : 2.4)
            ring(h24, inner: 12.9 / 30, outer: 20 / 30, okOpacity: 0.52, gap: big ? 1.8 : 3)
            Circle()
                .fill(nowDown ? Theme.down : Theme.ok)
                .frame(width: size * 12 / 30, height: size * 12 / 30)
            if let t = centerText {
                Text(t)
                    .font(.system(size: size * 0.21, weight: .bold))
                    .monospacedDigit()
                    .foregroundStyle(.white)
                    .minimumScaleFactor(0.5)
                    .lineLimit(1)
                    .frame(width: size * 12 / 30 * 0.9)
            }
        }
        .frame(width: size, height: size)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.25), value: d30)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.25), value: h24)
        .animation(reduceMotion ? nil : .easeInOut(duration: 0.25), value: nowDown)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
        .accessibilityAddTraits(.isImage)
    }

    private func ring(_ values: [Int], inner: CGFloat, outer: CGFloat, okOpacity: Double, gap: Double) -> some View {
        let n = max(values.count, 1)
        let step = 360.0 / Double(n)
        return ZStack {
            ForEach(Array(values.enumerated()), id: \.offset) { i, v in
                ArcSlice(inner: inner, outer: outer,
                         start: Double(i) * step + gap / 2, end: Double(i + 1) * step - gap / 2)
                    .fill(Self.color(v))
                    .opacity(v == 0 ? okOpacity : 1)
            }
        }
    }

    static func color(_ v: Int) -> Color {
        switch v {
        case 2: return Theme.down
        case 1: return Theme.degraded
        case 0: return Theme.ok
        default: return Theme.track
        }
    }
}

// MARK: Satır çizgisi

/// İzleyici satırı: son 24 saatin saatlik ortalama yanıt süresi; kesintili saat alt kenarda 3 pt kırmızı.
struct RowLine: View {
    var values: [Int?]
    var down: [Bool]
    var stroke: Color = Theme.line
    var accessibilityText: String
    /// Sabit ölçek (ör. CPU 0-100); nil ise satırın kendi aralığı.
    var fixedMax: Int? = nil

    var body: some View {
        Canvas { ctx, size in
            let n = max(values.count, down.count)
            guard n > 1 else { return }
            let slot = size.width / CGFloat(n - 1)
            let lineH = size.height - 5
            let nums = values.compactMap { $0 }
            if var lo = nums.min(), let hi = nums.max() {
                var span = max(Double(hi - lo), Double(hi) * 0.12, 1)
                if let fixedMax { lo = 0; span = Double(max(fixedMax, 1)) }
                var p = Path()
                var pen = false
                for (i, v) in values.enumerated() {
                    guard let v else { pen = false; continue }
                    let y = 2 + lineH * (1 - CGFloat(Double(v - lo) / span))
                    let pt = CGPoint(x: CGFloat(i) * slot, y: min(y, lineH))
                    if pen { p.addLine(to: pt) } else { p.move(to: pt); pen = true }
                }
                ctx.stroke(p, with: .color(stroke), style: StrokeStyle(lineWidth: 1.3, lineCap: .round, lineJoin: .round))
            }
            var i = 0
            while i < down.count {
                guard down[i] else { i += 1; continue }
                var j = i
                while j + 1 < down.count && down[j + 1] { j += 1 }
                let x0 = max(0, CGFloat(i) * slot - slot / 2), x1 = min(size.width, CGFloat(j) * slot + slot / 2)
                ctx.fill(Path(roundedRect: CGRect(x: x0, y: size.height - 3, width: max(x1 - x0, 3), height: 3), cornerRadius: 1.5),
                         with: .color(Theme.down))
                i = j + 1
            }
        }
        .frame(height: 20)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// Sorun kartı: son 30 kontrolün yanıt süresi, başarısız kontroller kesinti bandı (taslak lineChart:
/// alt boşluk %35, üst %15, kesinti dolgusu + 3 pt alt çubuk, son değerde nokta, altta saat etiketleri).
struct PingChart: View {
    struct Mark: Hashable {
        var index: Int
        var text: String
    }

    var pings: [Int?]
    var startLabel: String?
    var endLabel: String
    var accessibilityText: String
    /// Verilirse altta bu kontrollerin hizasında saat etiketleri (ilk sola, son sağa yaslı).
    var marks: [Mark] = []
    /// Çizim yüksekliği; iPad geniş yerleşimde 96 (Fable 2. tur #5).
    var height: CGFloat = 46

    var body: some View {
        VStack(spacing: 4) {
            Canvas { ctx, size in
                let n = pings.count
                guard n > 1 else { return }
                let slot = size.width / CGFloat(n - 1)
                let nums = pings.compactMap { $0 }
                let mn = Double(nums.min() ?? 0), mx = Double(nums.max() ?? 1)
                let span = max(mx - mn, 1)
                let lo = max(0, mn - span * 0.35), hi = mx + span * 0.15
                let top: CGFloat = 6
                let h = size.height - top
                // Kesinti bandı
                var i = 0
                while i < n {
                    guard pings[i] == nil else { i += 1; continue }
                    var j = i
                    while j + 1 < n && pings[j + 1] == nil { j += 1 }
                    let x0 = max(0, CGFloat(i) * slot - slot / 2), x1 = min(size.width, CGFloat(j) * slot + slot / 2)
                    ctx.fill(Path(CGRect(x: x0, y: top, width: x1 - x0, height: h)), with: .color(Theme.downFill))
                    ctx.fill(Path(roundedRect: CGRect(x: x0, y: size.height - 3, width: x1 - x0, height: 3), cornerRadius: 1.5),
                             with: .color(Theme.down))
                    i = j + 1
                }
                var line = Path(), area = Path()
                var pen = false, segStart: CGFloat = 0, last = CGPoint.zero
                func closeArea() {
                    area.addLine(to: CGPoint(x: last.x, y: size.height))
                    area.addLine(to: CGPoint(x: segStart, y: size.height))
                    area.closeSubpath()
                }
                for (k, v) in pings.enumerated() {
                    guard let v else {
                        if pen { closeArea() }
                        pen = false
                        continue
                    }
                    let pt = CGPoint(x: CGFloat(k) * slot, y: top + h * (1 - CGFloat((Double(v) - lo) / (hi - lo))))
                    if pen {
                        line.addLine(to: pt); area.addLine(to: pt)
                    } else {
                        line.move(to: pt); area.move(to: CGPoint(x: pt.x, y: size.height)); area.addLine(to: pt)
                        segStart = pt.x; pen = true
                    }
                    last = pt
                }
                if pen { closeArea() }
                ctx.fill(area, with: .color(Theme.lineFill))
                ctx.stroke(line, with: .color(Theme.line), style: StrokeStyle(lineWidth: 1.5, lineCap: .round, lineJoin: .round))
                if !nums.isEmpty {
                    ctx.fill(Path(ellipseIn: CGRect(x: last.x - 3, y: last.y - 3, width: 6, height: 6)), with: .color(Theme.line))
                }
            }
            .frame(height: height)
            if marks.isEmpty {
                HStack {
                    Text(startLabel ?? "")
                    Spacer()
                    Text(endLabel)
                }
                .font(.caption2.monospacedDigit())
                .foregroundStyle(Theme.ink2)
            } else {
                GeometryReader { g in
                    let n = max(pings.count - 1, 1)
                    ForEach(marks, id: \.self) { m in
                        let x = g.size.width * CGFloat(m.index) / CGFloat(n)
                        let first = m.index == 0, end = m.index >= n
                        Text(m.text)
                            .font(.system(size: 11).monospacedDigit())
                            .foregroundStyle(Theme.ink2)
                            .lineLimit(1)
                            .frame(width: 80, alignment: first ? .leading : (end ? .trailing : .center))
                            .position(x: first ? x + 40 : (end ? x - 40 : x), y: 7)
                    }
                }
                .frame(height: 13)
            }
        }
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

// MARK: Doluluk ölçeği, süre cetveli

/// Yüzde ölçeği; eşik varsa çentik, eşik aşılınca uyarı rengi.
struct FillMeter: View {
    var pct: Double
    var threshold: Double? = nil
    var accessibilityText: String

    var body: some View {
        let over = threshold.map { pct >= $0 } ?? false
        Canvas { ctx, size in
            let w = size.width, mid = size.height / 2
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: mid - 2, width: w, height: 4), cornerRadius: 2), with: .color(Theme.track))
            let f = CGFloat(min(max(pct, 0), 100) / 100)
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: mid - 2, width: max(w * f, 4), height: 4), cornerRadius: 2),
                     with: .color(over ? Theme.degraded : Theme.line.opacity(0.55)))
            if let t = threshold {
                let x = w * CGFloat(t / 100)
                ctx.fill(Path(CGRect(x: x - 0.75, y: 0, width: 1.5, height: size.height)), with: .color(Color.secondary))
            }
        }
        .frame(height: 10)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// Olay süresi: logaritmik 1 dk - 1 gün, açık olay kesinti renginde.
struct DurationRuler: View {
    var minutes: Double
    var open: Bool
    var accessibilityText: String

    static func fraction(_ minutes: Double) -> Double {
        max(0.06, min(1, log10(1 + max(minutes, 0)) / log10(1441)))
    }

    var body: some View {
        Canvas { ctx, size in
            ctx.fill(Path(roundedRect: CGRect(origin: .zero, size: size), cornerRadius: size.height / 2), with: .color(Theme.track))
            let w = size.width * CGFloat(Self.fraction(minutes))
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: 0, width: w, height: size.height), cornerRadius: size.height / 2),
                     with: .color(open ? Theme.down : Color.secondary.opacity(0.6)))
        }
        .frame(width: 56, height: 4)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

// MARK: Zaman şeridi, gönderim çubukları

/// Önümüzdeki 24 saat: koyu blok süren (ya da yeni) bakım, açık bloklar planlı olanlar; sol kenar şimdi.
struct TimeStrip: View {
    struct Block: Equatable {
        var start: Int
        var end: Int
        var ongoing: Bool
    }
    var blocks: [Block]
    var now: Int
    var height: CGFloat = 10
    /// Sürmekte olan / bu bakımın rengi (formda Theme.ink: hangisinin bu bakım olduğu belli olsun).
    var mainColor: Color = Theme.maintenance
    var accessibilityText: String

    var body: some View {
        Canvas { ctx, size in
            let w = size.width, h = size.height
            let span = 24.0 * 3600
            func x(_ t: Int) -> CGFloat { CGFloat(min(max(Double(t - now) / span, 0), 1)) * w }
            // Tam yükseklikte ray: bloklar havada kalmasın (FABLE 1).
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: 0, width: w, height: h), cornerRadius: min(4, h / 2)), with: .color(Theme.track))
            for b in blocks where b.end > now && b.start < now + Int(span) {
                let x0 = x(b.start), x1 = x(b.end)
                let r = b.ongoing ? CGRect(x: x0, y: 0, width: max(3, x1 - x0), height: h)
                                  : CGRect(x: x0, y: 2, width: max(3, x1 - x0), height: h - 4)
                ctx.fill(Path(roundedRect: r, cornerRadius: 3), with: .color(b.ongoing ? mainColor : Theme.maintenance.opacity(0.42)))
            }
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: 0, width: 2, height: h), cornerRadius: 1), with: .color(Theme.ink))
        }
        .frame(height: height)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// 14 günlük gönderim çubukları; en az bir gönderimi başarısız gün kırmızı.
struct SendBars: View {
    var sends: [Int]
    var failed: [Bool]
    var accessibilityText: String

    var body: some View {
        Canvas { ctx, size in
            let n = sends.count
            guard n > 0 else { return }
            let cw = size.width / CGFloat(n)
            let mx = CGFloat(max(sends.max() ?? 1, 1))
            for (i, v) in sends.enumerated() {
                let bad = i < failed.count && failed[i]
                let bh = max(2, (size.height - 2) * CGFloat(v) / mx)
                let r = CGRect(x: CGFloat(i) * cw + cw * 0.2, y: size.height - bh, width: cw * 0.6, height: bh)
                ctx.fill(Path(roundedRect: r, cornerRadius: 1.5), with: .color(bad ? Theme.down : Theme.ink.opacity(0.45)))
            }
        }
        .frame(height: 18)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}
