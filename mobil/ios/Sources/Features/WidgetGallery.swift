import SwiftUI
import WidgetKit

/// Yalnız ekran görüntüsü testleri için (-BekciWidgetGallery): widget ve kilit ekranı görünümlerini
/// sistem boyutlarında, örnek panel verisiyle çizer. Kullanıcı bu ekranı görmez.
struct WidgetGallery: View {
    @State private var problem: WidgetSnapshot?
    @State private var calm: WidgetSnapshot?

    private var now: Int { problem?.time ?? calm?.time ?? Int(Date().timeIntervalSince1970) }

    var body: some View {
        if ProcessInfo.processInfo.arguments.contains("-BekciLockGallery") {
            LockScreenGallery()
        } else {
            gallery
        }
    }

    private var gallery: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 10) {
                Text(L("widget.gallery")).font(.largeTitle.bold()).padding(.top, 8)
                if let calm, let problem {
                    HStack(spacing: 10) {
                        tile(.data(calm), .systemSmall, width: 170)
                        tile(.data(problem), .systemSmall, width: 170)
                    }
                    tile(.data(problem), .systemMedium, width: 350)
                    tile(.data(calm), .systemMedium, width: 350)
                    lock(problem)
                    lock(calm)
                    activities
                    HStack(spacing: 10) {
                        tile(.signedOut, .systemSmall, width: 170)
                        tile(.empty, .systemSmall, width: 170)
                    }
                }
            }
            .padding(.horizontal, 20)
        }
        .background(Theme.background)
        .task {
            calm = try? await WidgetSnapshot(home: DemoAPI(scenario: .calm).home())
            problem = try? await WidgetSnapshot(home: DemoAPI(scenario: .problem).home())
        }
    }

    /// Canlı Etkinlik kilit ekranı görünümü (545): sürüyor, onaylandı, düzeldi.
    private var activities: some View {
        let t = now - 18 * 60
        let attrs = IncidentActivityAttributes(incidentID: 1, title: "api.ornek.com", kind: "monitor")
        let states: [IncidentActivityAttributes.ContentState] = [
            .init(status: "open", started: t),
            .init(status: "acked", started: t, by: "kadir"),
            .init(status: "resolved", started: t, ended: now),
        ]
        return VStack(spacing: 8) {
            ForEach(states, id: \.self) { st in
                ActivityLockView(attributes: attrs, state: st)
                    .frame(width: 350)
                    .background(Theme.surface, in: RoundedRectangle(cornerRadius: 22, style: .continuous))
            }
        }
    }

    private func tile(_ c: WidgetContent, _ f: WidgetFamily, width: CGFloat) -> some View {
        WidgetBody(content: c, family: f, now: now)
            .padding(16)
            .frame(width: width, height: 170)
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 22, style: .continuous))
    }

    /// Kilit ekranı: koyu duvar kağıdı üzerinde beyaz (sistemin tek renk çizimine yakın).
    private func lock(_ s: WidgetSnapshot) -> some View {
        VStack(spacing: 10) {
            WidgetBody(content: .data(s), family: .accessoryInline, now: now)
                .font(.subheadline.weight(.semibold))
            HStack(spacing: 12) {
                WidgetBody(content: .data(s), family: .accessoryCircular, now: now)
                    .frame(width: 72, height: 72)
                WidgetBody(content: .data(s), family: .accessoryRectangular, now: now)
                    .padding(.horizontal, 10)
                    .frame(width: 172, height: 72)
                    .background(.white.opacity(0.18), in: RoundedRectangle(cornerRadius: 18, style: .continuous))
            }
        }
        .foregroundStyle(.white)
        .environment(\.colorScheme, .dark)
        .frame(maxWidth: .infinity)
        .padding(.vertical, 16)
        .background(LinearGradient(colors: [Color(UIColor(hex: 0x3B5B6E)), Color(UIColor(hex: 0x0C1116))],
                                   startPoint: .topLeading, endPoint: .bottomTrailing),
                    in: RoundedRectangle(cornerRadius: 22, style: .continuous))
    }
}

/// Yalnız ekran görüntüsü için (-BekciWidgetGallery -BekciLockGallery): kilit ekranı, taslaktaki S.lock ile aynı
/// yerleşim (tarih, saat, iki kilit ekranı aksesuarı, altta Canlı Etkinlik kartı).
struct LockScreenGallery: View {
    @Environment(\.colorScheme) private var scheme
    @State private var home: Home?
    @State private var snap: WidgetSnapshot?

    var body: some View {
        ZStack(alignment: .top) {
            RadialGradient(colors: scheme == .dark
                           ? [Color(UIColor(hex: 0x3B5B6E)), Color(UIColor(hex: 0x1D2B36)), Color(UIColor(hex: 0x0C1116))]
                           : [Color(UIColor(hex: 0xC9D8E0)), Color(UIColor(hex: 0x9DB3C0)), Color(UIColor(hex: 0x6C8492))],
                           center: UnitPoint(x: 0.3, y: 0.1), startRadius: 0, endRadius: 700)
                .ignoresSafeArea()
            if let home, let snap {
                VStack(spacing: 0) {
                    Text(dateText(home.time)).font(.system(size: 19, weight: .semibold)).opacity(0.9)
                        .padding(.top, 20)
                    Text(Fmt.time(home.time)).font(.system(size: 86, weight: .semibold))
                        .monospacedDigit().opacity(0.95).padding(.top, 4)
                    HStack(spacing: 12) {
                        WidgetBody(content: .data(snap), family: .accessoryCircular, now: home.time)
                            .frame(width: 72, height: 72)
                            .background(.white.opacity(0.18), in: Circle())
                        WidgetBody(content: .data(snap), family: .accessoryRectangular, now: home.time)
                            .padding(.horizontal, 12).padding(.vertical, 10)
                            .frame(width: 172, height: 72, alignment: .leading)
                            .background(.white.opacity(0.18), in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                    }
                    .padding(.top, 14)
                    Spacer()
                    activity(home).padding(.horizontal, 12).padding(.bottom, 120)
                }
                .foregroundStyle(.white)
                .environment(\.colorScheme, .dark)
            }
        }
        .accessibilityIdentifier("kilit-ekrani")
        .task {
            let h = try? await DemoAPI(scenario: .problem).home()
            home = h
            snap = h.map { WidgetSnapshot(home: $0) }
        }
    }

    private func dateText(_ t: Int) -> String {
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate("d MMMM EEEE")
        return f.string(from: Date(timeIntervalSince1970: TimeInterval(t)))
    }

    /// Canlı Etkinlik: en uzun süren izleyici kesintisi (sunucu uyarısı kesinti değildir, etkinlik açmaz).
    @ViewBuilder
    private func activity(_ h: Home) -> some View {
        let inc = h.openIncidents.filter { $0.kind == "monitor" }.min { $0.startedAt < $1.startedAt }
        if let inc {
            let now = h.time
            let total = max(60, now - (inc.startedAt - 45 * 60))
            let startFrac = CGFloat(inc.startedAt - (now - total)) / CGFloat(total)
            let el = max(0, now - inc.startedAt)
            VStack(alignment: .leading, spacing: 0) {
                HStack(spacing: 10) {
                    WatchDial(d30: Array(repeating: 0, count: 30), h24: h.dial?.h24 ?? Array(repeating: -1, count: 24), nowDown: true, size: 30,
                              accessibilityText: "")
                    VStack(alignment: .leading, spacing: 1) {
                        Text(L("lock.downTitle", inc.displayName)).font(.system(size: 16, weight: .semibold)).lineLimit(1)
                        if let c = inc.cause { Text(c).font(.system(size: 13)).opacity(0.75).lineLimit(1) }
                    }
                    Spacer(minLength: 6)
                    Text(el >= 3600 ? String(format: "%d:%02d:%02d", el / 3600, el / 60 % 60, el % 60) : String(format: "%d:%02d", el / 60, el % 60))
                        .font(.system(size: 26, weight: .semibold)).monospacedDigit()
                }
                GeometryReader { g in
                    let w = g.size.width
                    ZStack(alignment: .leading) {
                        Capsule().fill(.white.opacity(0.18)).frame(height: 6)
                        Capsule().fill(Color(UIColor(hex: 0xF97066)))
                            .frame(width: w * (1 - startFrac), height: 6).offset(x: w * startFrac)
                        Circle().fill(.white).frame(width: 8, height: 8).offset(x: w * startFrac + 8)
                    }
                    .frame(height: 18)
                }
                .frame(height: 18).padding(.top, 12)
                HStack {
                    Text(Fmt.time(now - total))
                    Spacer()
                    Text(L("lock.notified", Fmt.time(inc.startedAt + 60)))
                    Spacer()
                    Text(L("chart.now"))
                }
                .font(.system(size: 12)).opacity(0.7).padding(.top, 2).padding(.bottom, 10)
                HStack(spacing: 8) {
                    Text(L("action.snooze1h")).frame(maxWidth: .infinity, minHeight: 40)
                        .background(.white.opacity(0.16), in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                    Text(L("action.ack")).foregroundStyle(.black).frame(maxWidth: .infinity, minHeight: 40)
                        .background(.white, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                }
                .font(.system(size: 15, weight: .semibold))
            }
            .padding(.horizontal, 16).padding(.top, 16).padding(.bottom, 14)
            .background(Color(red: 20 / 255, green: 20 / 255, blue: 22 / 255).opacity(0.55),
                        in: RoundedRectangle(cornerRadius: 26, style: .continuous))
        }
    }
}
