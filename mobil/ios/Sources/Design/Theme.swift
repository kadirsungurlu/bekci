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
    static let inkOnFill = Color.dynamic(light: 0xFFFFFF, dark: 0x111316)
    static let quiet = Color(uiColor: .tertiarySystemFill)
    static let background = Color(uiColor: .systemGroupedBackground)
    static let surface = Color(uiColor: .secondarySystemGroupedBackground)
}

enum Tone {
    case down, degraded, maintenance, ok

    var color: Color {
        switch self {
        case .down: return Theme.down
        case .degraded: return Theme.degraded
        case .maintenance: return Theme.maintenance
        case .ok: return Theme.ok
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
    @ScaledMetric(relativeTo: .body) private var size: CGFloat = 11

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
            }
        }
        .frame(width: size, height: size)
        .accessibilityHidden(true)
    }
}

/// Son 24 saat: 48 dilimli ince şerit. Kırmızı dilim = o yarım saatte kesinti.
struct StripView: View {
    var buckets: [Bool?]
    var body: some View {
        Canvas { ctx, size in
            let n = buckets.count
            guard n > 0 else { return }
            let gap: CGFloat = 1.5
            let w = (size.width - gap * CGFloat(n - 1)) / CGFloat(n)
            for (i, b) in buckets.enumerated() {
                let x = CGFloat(i) * (w + gap)
                let rect = CGRect(x: x, y: 0, width: max(w, 1), height: size.height)
                switch b {
                case .some(true):
                    ctx.fill(Path(roundedRect: rect, cornerRadius: 1), with: .color(Theme.down))
                case .some(false):
                    ctx.fill(Path(roundedRect: rect, cornerRadius: 1), with: .color(Color.secondary.opacity(0.28)))
                case .none:
                    ctx.fill(Path(roundedRect: CGRect(x: x, y: size.height / 2 - 0.5, width: max(w, 1), height: 1), cornerRadius: 0.5), with: .color(Color.secondary.opacity(0.18)))
                }
            }
        }
        .frame(height: 14)
        .accessibilityElement()
        .accessibilityLabel(L("strip.label"))
        .accessibilityValue(L("strip.value", buckets.filter { $0 == true }.count))
    }
}

/// Sunucu satırı: CPU, bellek ve disk için üç ince parça.
struct ResourceBar: View {
    var cpu: Double?
    var mem: Double?
    var disk: Double?

    var body: some View {
        HStack(spacing: 3) {
            seg(cpu)
            seg(mem)
            seg(disk)
        }
        .frame(width: 66, height: 5)
        .accessibilityElement()
        .accessibilityLabel(L("bar.label"))
        .accessibilityValue(L("bar.value", pct(cpu), pct(mem), pct(disk)))
    }

    private func pct(_ v: Double?) -> String { v == nil ? "-" : Fmt.percent(v) }

    private func seg(_ v: Double?) -> some View {
        GeometryReader { g in
            ZStack(alignment: .leading) {
                Capsule().fill(Theme.quiet)
                if let v {
                    Capsule()
                        .fill((v >= 90) ? Theme.degraded : Color.secondary)
                        .frame(width: max(2, g.size.width * min(max(v, 0), 100) / 100))
                }
            }
        }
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
                RoundedRectangle(cornerRadius: 14, style: .continuous)
                    .fill(prominent ? Theme.ink : Theme.quiet)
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
