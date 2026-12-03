import SwiftUI
import WidgetKit

/// Yalnız ekran görüntüsü testleri için (-BekciWidgetGallery): widget ve kilit ekranı görünümlerini
/// sistem boyutlarında, örnek panel verisiyle çizer. Kullanıcı bu ekranı görmez.
struct WidgetGallery: View {
    @State private var problem: WidgetSnapshot?
    @State private var calm: WidgetSnapshot?

    private var now: Int { problem?.time ?? calm?.time ?? Int(Date().timeIntervalSince1970) }

    var body: some View {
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
