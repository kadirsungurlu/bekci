import SwiftUI

/// Ana ekranda nöbetçi bölümü (Pro, ÜRÜN-11j). Uç yoksa (402 lisans, 403, 404 eski panel) ya da
/// çizelge yoksa hiç görünmez. Editör+ (müdahale düzeyi) kendisi nöbette değilse 1/4/8 sa devralabilir.
struct OnCallLine: View {
    /// Bölüm görünürken üst boşluk; gizliyken yer kaplamaz.
    var top: CGFloat = 26
    @Environment(AppState.self) private var state
    @State private var rows: [OnCallRow] = []
    @State private var busy = false
    @State private var error: String?

    private var api: OnCallAPI? { state.api as? OnCallAPI }
    private var canTake: Bool { state.account?.canAct == true }

    var body: some View {
        VStack(alignment: .leading, spacing: 0) {
            // Görevin her zaman çalışması için sıfır yükseklikli taban.
            Color.clear.frame(height: 0)
            if !rows.isEmpty {
                VStack(alignment: .leading, spacing: 0) {
                    SectionTitle(L("oncall.title")).padding(.bottom, 8)
                    VStack(spacing: 0) {
                        ForEach(Array(rows.enumerated()), id: \.element.id) { i, r in
                            if i > 0 { Divider().overlay(Theme.sep).padding(.leading, 16) }
                            row(r)
                        }
                    }
                    .background(RoundedRectangle(cornerRadius: 14, style: .continuous).fill(Theme.surface))
                }
                .padding(.top, top)
            }
        }
        .frame(maxWidth: .infinity, alignment: .leading)
        .task(id: state.loadedAt) { await load() }
        .alert(L("oncall.failed"), isPresented: Binding(get: { error != nil }, set: { if !$0 { error = nil } })) {
            Button(L("common.close"), role: .cancel) { error = nil }
        } message: { Text(error ?? "") }
    }

    private func row(_ r: OnCallRow) -> some View {
        HStack(alignment: .center, spacing: 12) {
            VStack(alignment: .leading, spacing: 2) {
                Text(who(r)).font(.body.weight(.semibold))
                    .foregroundStyle(r.isGap ? Theme.degraded : Theme.ink).lineLimit(1)
                Text(detail(r)).font(.footnote).foregroundStyle(Theme.ink2).lineLimit(2)
            }
            .accessibilityElement(children: .combine)
            Spacer(minLength: 8)
            if canTake && !r.isMe {
                Menu {
                    ForEach([1, 4, 8], id: \.self) { h in
                        Button(L("oncall.hours", h)) { Task { await take(r, hours: h) } }
                    }
                } label: {
                    Text(L("oncall.take")).font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                        .padding(.horizontal, 14).frame(minHeight: 44)
                        .background(Capsule().fill(Theme.quiet))
                }
                .disabled(busy)
                .accessibilityHint(L("oncall.takeHint", r.name))
            }
        }
        .padding(.leading, 16).padding(.trailing, 12).padding(.vertical, 8)
        .frame(minHeight: 60)
    }

    private func who(_ r: OnCallRow) -> String {
        if r.isGap { return L("oncall.gap") }
        if r.isMe { return L("oncall.you") }
        return r.userName ?? "-"
    }

    private func detail(_ r: OnCallRow) -> String {
        guard let u = r.now.until, u > 0 else { return r.name }
        return L(r.now.override == true ? "oncall.untilOverride" : "oncall.until", r.name, Self.when(u))
    }

    /// Bugünse yalnız saat, değilse kısa tarih + saat.
    static func when(_ unix: Int) -> String {
        let d = Date(timeIntervalSince1970: TimeInterval(unix))
        if Calendar.current.isDateInToday(d) { return Fmt.time(unix) }
        let f = DateFormatter()
        f.locale = Locale.current
        f.setLocalizedDateFormatFromTemplate("d MMM HH:mm")
        return f.string(from: d)
    }

    private func load() async {
        guard let api else { rows = []; return }
        // 402/403/404 ya da ağ hatası: bölüm gizlenir (Pro yok, yetki yok, eski panel).
        rows = (try? await api.onCallNow()) ?? []
    }

    private func take(_ r: OnCallRow, hours: Int) async {
        guard let api else { return }
        busy = true
        defer { busy = false }
        do {
            try await api.takeOver(scheduleId: r.id, hours: hours)
            await load()
        } catch {
            self.error = AppState.errorText(error)
        }
    }
}
