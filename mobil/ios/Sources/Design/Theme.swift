import SwiftUI
import UIKit

// Belirteçler: MOBIL-TASARIM.md. Renk yalnız anlam taşır; zemin ve yazı sistem renkleridir.

extension UIColor {
    convenience init(hex: UInt32) {
        self.init(
            red: CGFloat((hex >> 16) & 0xFF) / 255,
            green: CGFloat((hex >> 8) & 0xFF) / 255,
            blue: CGFloat(hex & 0xFF) / 255,
            alpha: 1
        )
    }
}

extension Color {
    static func dynamic(light: UInt32, dark: UInt32) -> Color {
        Color(UIColor { $0.userInterfaceStyle == .dark ? UIColor(hex: dark) : UIColor(hex: light) })
    }
}

enum Theme {
    static let down = Color.dynamic(light: 0xD92D20, dark: 0xF97066)
    static let degraded = Color.dynamic(light: 0xB54708, dark: 0xFDB022)
    static let maintenance = Color.dynamic(light: 0x5B6B7F, dark: 0x9AA8BA)
    /// Marka yeşili yalnız "sorunsuz" işaretinde (ve uygulama ikonunda).
    static let ok = Color(UIColor(hex: 0x0E9F6E))
    /// Eylem düğmeleri mürekkep renginde; ayrı vurgu rengi yok.
    static let ink = Color.dynamic(light: 0x1C1F24, dark: 0xF2F3F5)
    /// Anahtar (Toggle) açık izi: koyuda mürekkep beyaza yakın olduğundan beyaz
    /// topuz kayboluyordu (Fable 18); koyuda orta ton arduvaz.
    static let toggleOn = Color.dynamic(light: 0x1C1F24, dark: 0x6B7A90)
    /// Bölmeli seçicide seçili parça. Koyuda kart zemini (#1C1C1E) siyah üstündeki izle aynı renge
    /// düşüyordu; sistem seçicisinin koyu tonu kullanılır.
    static let segmentOn = Color.dynamic(light: 0xFFFFFF, dark: 0x636366)
    static let inkOnFill = Color.dynamic(light: 0xFFFFFF, dark: 0x111316)
    static let quiet = Color(uiColor: .tertiarySystemFill)
    static let background = Color(uiColor: .systemGroupedBackground)
    static let surface = Color(uiColor: .secondarySystemGroupedBackground)
    /// Grafik çizgisi: mürekkep .72 (MOBIL-TASARIM-2 6.1), dolgu .055.
    static let line = ink.opacity(0.72)
    static let lineFill = ink.opacity(0.055)
    /// Grafik izi (boş dilim, ölçek zemini).
    /// Taslak --track: açıkta rgba(60,60,67,.10), koyuda beyaz .10.
    static let track = rgba(light: (60, 60, 67, 0.10), dark: (255, 255, 255, 0.10))
    /// Taslak --ink2 / --ink3 (ikincil ve sönük yazı).
    static let ink2 = rgba(light: (60, 60, 67, 0.62), dark: (235, 235, 245, 0.60))
    static let ink3 = rgba(light: (60, 60, 67, 0.30), dark: (235, 235, 245, 0.28))
    /// Taslak --downFill (kesinti bandı).
    static let downFill = rgba(light: (217, 45, 32, 0.10), dark: (249, 112, 102, 0.14))
    /// Liste ayırıcı (taslak --sep).
    static let sep = rgba(light: (60, 60, 67, 0.16), dark: (84, 84, 88, 0.55))

    static func rgba(light: (CGFloat, CGFloat, CGFloat, CGFloat), dark: (CGFloat, CGFloat, CGFloat, CGFloat)) -> Color {
        Color(UIColor { t in
            let c = t.userInterfaceStyle == .dark ? dark : light
            return UIColor(red: c.0 / 255, green: c.1 / 255, blue: c.2 / 255, alpha: c.3)
        })
    }
}

enum Tone {
    /// idle: bağlantı bekleyen ya da devre dışı (renksiz, içi boş daire).
    case down, degraded, maintenance, ok, idle

    var color: Color {
        switch self {
        case .down: return Theme.down
        case .degraded: return Theme.degraded
        case .maintenance: return Theme.maintenance
        case .ok: return Theme.ok
        case .idle: return .secondary
        }
    }
}

struct TriangleShape: Shape {
    func path(in rect: CGRect) -> Path {
        var p = Path()
        p.move(to: CGPoint(x: rect.midX, y: rect.minY))
        p.addLine(to: CGPoint(x: rect.maxX, y: rect.maxY))
        p.addLine(to: CGPoint(x: rect.minX, y: rect.maxY))
        p.closeSubpath()
        return p
    }
}

/// Renk körlüğüne dayanıklı işaret: kare = kesinti, üçgen = uyarı, eşkenar dörtgen = bakım, daire = sorunsuz.
struct StatusMark: View {
    var tone: Tone
    var scale: CGFloat = 1
    @ScaledMetric(relativeTo: .body) private var base: CGFloat = 11
    private var size: CGFloat { base * scale }

    var body: some View {
        Group {
            switch tone {
            case .down:
                RoundedRectangle(cornerRadius: 2).fill(tone.color)
            case .degraded:
                TriangleShape().fill(tone.color)
            case .maintenance:
                Rectangle().fill(tone.color).rotationEffect(.degrees(45)).scaleEffect(0.78)
            case .ok:
                Circle().fill(tone.color)
            case .idle:
                Circle().strokeBorder(tone.color, lineWidth: 1.5)
            }
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

/// Son 24 saat: soluk ince bir çizgi; yalnız kesinti dilimleri renkli ve biraz kalın.
/// Bitişik kesinti dilimleri tek parça çizilir, ayrık kutucuk yok.
struct StripView: View {
    var buckets: [Bool?]
    var body: some View {
        Canvas { ctx, size in
            let n = buckets.count
            guard n > 0 else { return }
            let slot = size.width / CGFloat(n)
            let midY = size.height / 2
            ctx.fill(Path(roundedRect: CGRect(x: 0, y: midY - 1, width: size.width, height: 2), cornerRadius: 1),
                     with: .color(Color.secondary.opacity(0.22)))
            var i = 0
            while i < n {
                guard buckets[i] == true else { i += 1; continue }
                var j = i
                while j + 1 < n && buckets[j + 1] == true { j += 1 }
                let rect = CGRect(x: CGFloat(i) * slot, y: midY - 3, width: max(CGFloat(j - i + 1) * slot, 4), height: 6)
                ctx.fill(Path(roundedRect: rect.intersection(CGRect(origin: .zero, size: size)), cornerRadius: 3), with: .color(Theme.down))
                i = j + 1
            }
        }
        .frame(height: 10)
        .accessibilityElement()
        .accessibilityLabel(L("strip.label"))
        .accessibilityValue(L("strip.value", buckets.filter { $0 == true }.count))
    }
}

/// Bekci işareti: üç eş merkezli daire (web/public/favicon.svg ile aynı, 64 birimlik kutu: r 30/20/12, opaklık .22/.35/1).
struct BrandMark: View {
    var color: Color
    var body: some View {
        Canvas { ctx, size in
            let k = min(size.width, size.height) / 64
            let c = CGPoint(x: size.width / 2, y: size.height / 2)
            for (r, o) in [(30.0, 0.22), (20.0, 0.35), (12.0, 1.0)] {
                let rr = CGFloat(r) * k
                ctx.fill(Path(ellipseIn: CGRect(x: c.x - rr, y: c.y - rr, width: rr * 2, height: rr * 2)),
                         with: .color(color.opacity(o)))
            }
        }
        .aspectRatio(1, contentMode: .fit)
        .accessibilityHidden(true)
    }
}

/// Alt çubukta sabit duran büyük eylem düğmesi (50 pt).
struct ActionButtonStyle: ButtonStyle {
    var prominent: Bool
    @Environment(\.isEnabled) private var isEnabled

    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .font(.body.weight(.semibold))
            .foregroundStyle(prominent ? Theme.inkOnFill : Theme.ink)
            .frame(maxWidth: .infinity, minHeight: 50)
            .background(
                // İkincil düğme saydam sistem dolgusu taşır; zemin önce boyanır ki eylem çubuğunda
                // altından kayan içerik okunmasın (590 Fable 1).
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(prominent ? Theme.ink : Theme.quiet)
                    .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.background))
            )
            .opacity(isEnabled ? (configuration.isPressed ? 0.8 : 1) : 0.4)
    }
}

struct SectionTitle: View {
    var text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text)
            .font(.title3.weight(.semibold))
            .accessibilityAddTraits(.isHeader)
    }
}

/// StatusMark + 10 pt boşluktan sonraki metnin sol hizası: alt satırlar başlıkla aynı çizgide başlar
/// (işaret Dynamic Type ile büyüdüğü için sabit 24 pt 3 pt kayıyordu; 590 Fable 10).
struct MarkIndent: ViewModifier {
    @ScaledMetric(relativeTo: .body) private var mark: CGFloat = 11
    func body(content: Content) -> some View { content.padding(.leading, mark + 10) }
}

extension View {
    func markIndent() -> some View { modifier(MarkIndent()) }
}
