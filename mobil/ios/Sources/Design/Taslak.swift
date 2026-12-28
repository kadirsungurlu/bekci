import SwiftUI
import UIKit

// Onaylı HTML taslağın (denetim-mobil/tasarim2/taslak.html) CSS ölçüleri: büyük başlık, gruplu satırlar (.fg/.fr),
// süzgeç çipleri (.fl), bölümlü seçici (.seg), anahtar (.sw), adımlayıcı (.stp), form gezinme çubuğu (.fnav),
// zaman şeridi (strip). Renkler taslağın telefon değişkenleri (açık + koyu).

enum TK {
    private static func rgba(_ l: (CGFloat, CGFloat, CGFloat, CGFloat), _ d: (CGFloat, CGFloat, CGFloat, CGFloat)) -> Color {
        Color(UIColor { t in
            let c = t.userInterfaceStyle == .dark ? d : l
            return UIColor(red: c.0 / 255, green: c.1 / 255, blue: c.2 / 255, alpha: c.3)
        })
    }

    /// --ink2
    static let ink2 = rgba((60, 60, 67, 0.62), (235, 235, 245, 0.60))
    /// --ink3
    static let ink3 = rgba((60, 60, 67, 0.30), (235, 235, 245, 0.28))
    /// --sep
    static let sep = rgba((60, 60, 67, 0.16), (84, 84, 88, 0.55))
    /// --track
    static let track = rgba((60, 60, 67, 0.10), (255, 255, 255, 0.10))
    /// --quiet
    static let quiet = rgba((118, 118, 128, 0.12), (118, 118, 128, 0.24))
    /// --fill
    static let fill = rgba((28, 31, 36, 0.055), (255, 255, 255, 0.07))
    /// --line
    static let line = rgba((28, 31, 36, 0.72), (242, 243, 245, 0.78))
    /// --downFill
    static let downFill = rgba((217, 45, 32, 0.10), (249, 112, 102, 0.14))
    /// --warnFill
    static let warnFill = rgba((181, 71, 8, 0.12), (253, 176, 34, 0.14))
    /// --btnInk / --btnOn
    static let btnInk = Color.dynamic(light: 0x1C1F24, dark: 0xF2F3F5)
    static let btnOn = Color.dynamic(light: 0xFFFFFF, dark: 0x111316)
    static let bg = Color.dynamic(light: 0xF2F2F7, dark: 0x000000)
    static let surface = Color.dynamic(light: 0xFFFFFF, dark: 0x1C1C1E)

    /// .large: 34 pt kalın, -0.01em.
    static let largeFont = Font.system(size: 34, weight: .bold)
    /// .sec h3: 20 pt yarı kalın.
    static let secFont = Font.system(size: 20, weight: .semibold)
}

// MARK: Büyük başlık (sekme kökleri; sistem gezinme çubuğu gizli)

struct TKLargeTitle<Trailing: View>: View {
    var text: String
    @ViewBuilder var trailing: Trailing

    var body: some View {
        HStack(alignment: .center, spacing: 12) {
            Text(text)
                .font(TK.largeFont)
                .tracking(-0.34)
                .lineLimit(1)
                .minimumScaleFactor(0.7)
                .accessibilityAddTraits(.isHeader)
            Spacer(minLength: 0)
            trailing
        }
        .padding(.top, 6)
        .padding(.bottom, 14)
    }
}

extension TKLargeTitle where Trailing == EmptyView {
    init(_ text: String) {
        self.text = text
        self.trailing = EmptyView()
    }
}

/// .plus / .back: yüzey renginde daire, ince ayırıcı halkası.
struct TKCircleIcon: View {
    var systemName: String
    var size: CGFloat = 40
    var body: some View {
        Image(systemName: systemName)
            .font(.system(size: size * 0.42, weight: .medium))
            .foregroundStyle(Theme.ink)
            .frame(width: size, height: size)
            .background(TK.surface, in: Circle())
            .overlay(Circle().strokeBorder(TK.sep, lineWidth: 0.5))
            .contentShape(Circle())
    }
}

// MARK: Gruplu satırlar (.fg / .fr / .frx)

/// .fh: grup başlığı (13 pt, ink2, 16 pt içeriden).
struct TKHeader: View {
    var text: String
    var top: CGFloat = 20
    init(_ text: String, top: CGFloat = 20) { self.text = text; self.top = top }
    var body: some View {
        Text(text)
            .font(.system(size: 13))
            .foregroundStyle(TK.ink2)
            .padding(.leading, 16)
            .padding(.top, top)
            .padding(.bottom, 7)
            .accessibilityAddTraits(.isHeader)
    }
}

/// .ff: grup altı açıklama.
struct TKFooter: View {
    var text: String
    init(_ text: String) { self.text = text }
    var body: some View {
        Text(text)
            .font(.system(size: 13))
            .foregroundStyle(TK.ink2)
            .lineSpacing(1.5)
            .padding(.horizontal, 16)
            .padding(.top, 7)
            .frame(maxWidth: .infinity, alignment: .leading)
    }
}

/// .fg: yüzey, 14 pt köşe.
struct TKGroup<Content: View>: View {
    var radius: CGFloat = 14
    @ViewBuilder var content: Content
    var body: some View {
        VStack(alignment: .leading, spacing: 0) { content }
            .frame(maxWidth: .infinity, alignment: .leading)
            .background(TK.surface, in: RoundedRectangle(cornerRadius: radius, style: .continuous))
            .clipShape(RoundedRectangle(cornerRadius: radius, style: .continuous))
    }
}

/// Satırlar arası .5 pt ayırıcı (soldan 16 pt).
struct TKSep: View {
    var leading: CGFloat = 16
    var body: some View {
        Rectangle().fill(TK.sep).frame(height: 0.5).padding(.leading, leading)
    }
}

struct TKChevron: View {
    var body: some View {
        Image(systemName: "chevron.right")
            .font(.system(size: 14, weight: .semibold))
            .foregroundStyle(TK.ink3)
            .accessibilityHidden(true)
    }
}

/// Satır glifi (taslak G): tek renk, 20 pt kutu, ink2.
enum TKGlyphKind { case maint, page, bell, probe, tag, users, log, gear, key, phone, lock, hand, help, info, doc }

struct TKGlyph: View {
    var kind: TKGlyphKind
    var body: some View {
        Group {
            if kind == .page {
                Canvas { ctx, size in
                    let k = size.width / 20
                    let st = StrokeStyle(lineWidth: 1.6 * k, lineCap: .round)
                    ctx.stroke(Path(roundedRect: CGRect(x: 3 * k, y: 3 * k, width: 14 * k, height: 14 * k), cornerRadius: 3 * k),
                               with: .foreground, style: st)
                    var p = Path()
                    p.move(to: CGPoint(x: 6.5 * k, y: 8 * k)); p.addLine(to: CGPoint(x: 13.5 * k, y: 8 * k))
                    p.move(to: CGPoint(x: 6.5 * k, y: 11 * k)); p.addLine(to: CGPoint(x: 13.5 * k, y: 11 * k))
                    p.move(to: CGPoint(x: 6.5 * k, y: 14 * k)); p.addLine(to: CGPoint(x: 10.5 * k, y: 14 * k))
                    ctx.stroke(p, with: .foreground, style: st)
                }
                .frame(width: 20, height: 20)
            } else {
                Image(systemName: symbol)
                    .font(.system(size: 17, weight: .regular))
            }
        }
        .foregroundStyle(TK.ink2)
        .frame(width: 22)
        .accessibilityHidden(true)
    }

    private var symbol: String {
        switch kind {
        case .maint: return "wrench.adjustable"
        case .page: return "doc.plaintext"
        case .bell: return "bell"
        case .probe: return "dot.radiowaves.left.and.right"
        case .tag: return "tag"
        case .users: return "person.2"
        case .log: return "clock"
        case .gear: return "sun.max"
        case .key: return "key.horizontal"
        case .phone: return "iphone"
        case .lock: return "lock"
        case .hand: return "hand.raised"
        case .help: return "questionmark.circle"
        case .info: return "info.circle"
        case .doc: return "doc.text"
        }
    }
}

/// .fr: glif + ad + değer + ok; ext verilirse .frx (alt satırda küçük grafik, soldan 32 pt).
struct TKFRow<Ext: View>: View {
    var glyph: TKGlyphKind?
    var title: String
    var value: String = ""
    var valueColor: Color = TK.ink2
    var chevron: Bool = true
    @ViewBuilder var ext: Ext

    var body: some View {
        if Ext.self == EmptyView.self {
            line.frame(minHeight: 46).padding(.leading, 16).padding(.trailing, 14)
        } else {
            VStack(alignment: .leading, spacing: 4) {
                line.frame(minHeight: 30)
                ext.padding(.leading, glyph == nil ? 0 : 32)
            }
            .padding(.leading, 16).padding(.trailing, 14)
            .padding(.top, 10).padding(.bottom, 12)
        }
    }

    private var line: some View {
        HStack(spacing: 10) {
            if let glyph { TKGlyph(kind: glyph) }
            Text(title).font(.body).foregroundStyle(Theme.ink).lineLimit(1)
                .layoutPriority(1)
            Spacer(minLength: 0)
            if !value.isEmpty {
                Text(value).font(.body).foregroundStyle(valueColor).lineLimit(1).monospacedDigit()
            }
            if chevron { TKChevron() }
        }
        .contentShape(Rectangle())
    }
}

extension TKFRow where Ext == EmptyView {
    init(glyph: TKGlyphKind? = nil, title: String, value: String = "", valueColor: Color = TK.ink2, chevron: Bool = true) {
        self.glyph = glyph
        self.title = title
        self.value = value
        self.valueColor = valueColor
        self.chevron = chevron
        self.ext = EmptyView()
    }
}

/// Satır düğmesi: basılıyken hafif gölge, metin rengi değişmez.
struct TKRowButtonStyle: ButtonStyle {
    func makeBody(configuration: Configuration) -> some View {
        configuration.label
            .background(configuration.isPressed ? TK.quiet : Color.clear)
    }
}

// MARK: Çip, bölümlü seçici, anahtar, adımlayıcı

/// .fl div: 34 pt kapsül, 14 pt orta kalın; seçili mürekkep zemin.
struct TKChip: View {
    var text: String
    var on: Bool
    var menu: Bool = false
    var body: some View {
        HStack(spacing: 6) {
            Text(text).font(.system(size: 14, weight: .medium)).lineLimit(1)
            if menu { Image(systemName: "chevron.down").font(.system(size: 10, weight: .semibold)) }
        }
        .foregroundStyle(on ? TK.btnOn : Theme.ink)
        .padding(.horizontal, 13)
        .frame(height: 34)
        .background(on ? TK.btnInk : TK.quiet, in: Capsule())
        .contentShape(Capsule())
    }
}

/// .seg: sessiz zemin, 2 pt iç boşluk, seçili parça yüzey + gölge.
struct TKSegmented<T: Hashable>: View {
    var items: [(T, String)]
    @Binding var selection: T
    var body: some View {
        HStack(spacing: 0) {
            ForEach(Array(items.enumerated()), id: \.offset) { _, it in
                let on = it.0 == selection
                Button { selection = it.0 } label: {
                    Text(it.1)
                        .font(.system(size: 14, weight: on ? .semibold : .medium))
                        .foregroundStyle(Theme.ink)
                        .lineLimit(1)
                        .frame(maxWidth: .infinity)
                        .frame(height: 32)
                        .background {
                            if on {
                                RoundedRectangle(cornerRadius: 8, style: .continuous).fill(Theme.segmentOn)
                                    .shadow(color: .black.opacity(0.12), radius: 1.5, y: 1)
                            }
                        }
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .accessibilityAddTraits(on ? .isSelected : [])
            }
        }
        .padding(2)
        .background(TK.quiet, in: RoundedRectangle(cornerRadius: 10, style: .continuous))
    }
}

/// .sw: 51x31; açıkken mürekkep iz + ters renk topuz.
struct TKToggleStyle: ToggleStyle {
    func makeBody(configuration: Configuration) -> some View {
        HStack(spacing: 10) {
            configuration.label
            Spacer(minLength: 0)
            ZStack(alignment: configuration.isOn ? .trailing : .leading) {
                Capsule().fill(configuration.isOn ? TK.btnInk : TK.quiet)
                Circle()
                    .fill(configuration.isOn ? TK.btnOn : Color.white)
                    .shadow(color: .black.opacity(0.18), radius: 2, y: 2)
                    .padding(2)
            }
            .frame(width: 51, height: 31)
            .animation(.snappy(duration: 0.2), value: configuration.isOn)
        }
        .contentShape(Rectangle())
        .onTapGesture { configuration.isOn.toggle() }
        .accessibilityElement(children: .combine)
        .accessibilityAddTraits(.isToggle)
    }
}

/// .stp: 32 pt yüksek, iki 44 pt parça, arada ince çizgi.
struct TKStepper: View {
    var canDec: Bool = true
    var canInc: Bool = true
    var dec: () -> Void
    var inc: () -> Void
    var body: some View {
        HStack(spacing: 0) {
            Button(action: dec) {
                Text("\u{2212}").font(.system(size: 20)).frame(width: 44, height: 32).contentShape(Rectangle())
            }
            .disabled(!canDec)
            .accessibilityLabel(L("tk.decrease"))
            Rectangle().fill(TK.sep).frame(width: 0.5, height: 18)
            Button(action: inc) {
                Text("+").font(.system(size: 20)).frame(width: 44, height: 32).contentShape(Rectangle())
            }
            .disabled(!canInc)
            .accessibilityLabel(L("tk.increase"))
        }
        .buttonStyle(.plain)
        .foregroundStyle(Theme.ink)
        .background(TK.quiet, in: RoundedRectangle(cornerRadius: 9, style: .continuous))
    }
}

// MARK: Form gezinme çubuğu (.fnav)

struct TKFormNav: View {
    var title: String
    var cancel: String
    var primary: String
    var primaryEnabled: Bool = true
    var onCancel: () -> Void
    var onPrimary: () -> Void

    var body: some View {
        ZStack {
            Text(title).font(.system(size: 17, weight: .semibold)).lineLimit(1)
                .padding(.horizontal, 96)
                .accessibilityAddTraits(.isHeader)
            HStack {
                Button(cancel, action: onCancel)
                    .font(.system(size: 17))
                    .foregroundStyle(TK.ink2)
                    .frame(minHeight: 44)
                Spacer()
                Button(action: onPrimary) {
                    Text(primary).font(.system(size: 17, weight: .semibold))
                        .foregroundStyle(TK.btnOn)
                        .padding(.horizontal, 16)
                        .frame(height: 36)
                        .background(TK.btnInk, in: Capsule())
                        .frame(minHeight: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .disabled(!primaryEnabled)
                .opacity(primaryEnabled ? 1 : 0.35)
            }
        }
        .frame(height: 44)
        .padding(.bottom, 2)
    }
}

// MARK: Zaman şeridi (taslak strip)

/// Önümüzdeki 24 saat: ortada 4 pt iz, koyu blok süren/yeni bakım (tam yükseklik), açık bloklar planlı (.42),
/// sol kenarda 2 pt "şimdi" çizgisi; isteğe bağlı alt etiketler (saat cinsinden konum).
struct TKStrip: View {
    struct Mark { var text: String; var hours: Double; var anchor: UnitPoint }
    var blocks: [TimeStrip.Block]
    var now: Int
    var height: CGFloat = 10
    var mainColor: Color = Theme.maintenance
    var labels: [Mark] = []
    var accessibilityText: String
    private static let pad: CGFloat = 2

    var body: some View {
        Canvas { ctx, size in
            // Tuval iki yandan 2 pt geniş (aşağıdaki eksi boşluk): uçtaki etiket ve bloklar kesilmez, iz metinle hizalı kalır.
            let pad = Self.pad, w = size.width - 2 * pad, h = height
            let span = 24.0 * 3600
            func x(_ t: Int) -> CGFloat { pad + CGFloat(min(max(Double(t - now) / span, 0), 1)) * w }
            ctx.fill(Path(roundedRect: CGRect(x: pad, y: h / 2 - 2, width: w, height: 4), cornerRadius: 2), with: .color(TK.track))
            for b in blocks where b.end > now && b.start < now + Int(span) {
                let x0 = min(x(b.start), pad + w - 3), x1 = x(b.end)
                let r = b.ongoing ? CGRect(x: x0, y: 0, width: max(3, x1 - x0), height: h)
                                  : CGRect(x: x0, y: 2, width: max(3, x1 - x0), height: h - 4)
                ctx.fill(Path(roundedRect: r, cornerRadius: 3), with: .color(b.ongoing ? mainColor : Theme.maintenance.opacity(0.42)))
            }
            ctx.fill(Path(roundedRect: CGRect(x: pad, y: 0, width: 2, height: h), cornerRadius: 1), with: .color(Theme.ink))
            for l in labels {
                let lx = pad + CGFloat(l.hours / 24) * w
                ctx.draw(Text(l.text).font(.system(size: 11)).foregroundStyle(TK.ink2),
                         at: CGPoint(x: lx, y: h + 3), anchor: l.anchor)
            }
        }
        .frame(height: height + (labels.isEmpty ? 0 : 17))
        .padding(.horizontal, -Self.pad)
        .accessibilityElement()
        .accessibilityLabel(accessibilityText)
    }
}

/// Durum işareti (taslak .mk): 14 pt kutu; nokta 10, kare 10 (2 köşe), üçgen 12x10, bakım 10x3 çubuk, boş halka.
struct TKMark: View {
    var tone: Tone
    var paused: Bool = false
    var body: some View {
        Group {
            if paused || tone == .idle {
                Circle().strokeBorder(TK.ink3, lineWidth: 1.5).frame(width: 10, height: 10)
            } else {
                switch tone {
                case .down: RoundedRectangle(cornerRadius: 2).fill(Theme.down).frame(width: 10, height: 10)
                case .degraded: TriangleShape().fill(Theme.degraded).frame(width: 12, height: 10)
                case .maintenance: RoundedRectangle(cornerRadius: 1.5).fill(Theme.maintenance).frame(width: 10, height: 3)
                default: Circle().fill(Theme.ok).frame(width: 10, height: 10)
                }
            }
        }
        .frame(width: 14, height: 14)
        .accessibilityHidden(true)
    }
}

// MARK: Okunur genişlik (522 iPad)

extension View {
    /// iPad'de içerik çok genişlemesin: en çok 720 pt, ortalı. iPhone'da etkisiz.
    func tkReadable() -> some View {
        frame(maxWidth: 720).frame(maxWidth: .infinity)
    }
}

// MARK: Form grubu (Fable 17)

/// Sistem Form'unun büyük grup köşesi yerine taslak .fg grubu: 14 pt köşe, satırlar arası
/// .5 pt ayırıcı, satır en az 46 pt. ScrollView içinde kullanılır; satırlar ViewBuilder çocuklarıdır.
struct TKFormSection<Content: View>: View {
    var header: String? = nil
    var footer: String? = nil
    @ViewBuilder var content: Content

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            if let header { TKHeader(header, top: 22) }
            _VariadicView.Tree(TKFormRows()) { content }
            if let footer { TKFooter(footer) }
        }
    }
}

/// Çocukları tek tek satıra çevirir; boşsa grup hiç çizilmez (Form'daki boş bölüm gibi).
struct TKFormRows: _VariadicView_UnaryViewRoot {
    @ViewBuilder
    func body(children: _VariadicView.Children) -> some View {
        if !children.isEmpty {
            let last = children.last?.id
            TKGroup {
                ForEach(children) { child in
                    child
                        .padding(.horizontal, 16)
                        .padding(.vertical, 8)
                        .frame(maxWidth: .infinity, minHeight: 46, alignment: .leading)
                    if child.id != last { TKSep() }
                }
            }
        }
    }
}
