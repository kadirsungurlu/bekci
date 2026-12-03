import SwiftUI

/// İzleyici listesi: Durum ekranında kısa liste, "Tümü" ile tam liste.
/// Sıra: kesinti, bekleyen, bakım, sorunsuz, duraklatılmış; aynı grupta ada göre.
enum MonitorOrder {
    static func rank(_ m: MonitorItem) -> Int {
        if m.isPaused { return 4 }
        if m.inMaintenance == true || m.status == MonitorStatus.maintenance { return 2 }
        switch m.status {
        case MonitorStatus.down: return 0
        case MonitorStatus.pending: return 1
        default: return 3
        }
    }

    static func sorted(_ list: [MonitorItem]) -> [MonitorItem] {
        list.sorted {
            let a = rank($0), b = rank($1)
            return a != b ? a < b : $0.name.localizedStandardCompare($1.name) == .orderedAscending
        }
    }
}

struct MonitorRow: View {
    var m: MonitorItem

    private var tone: Tone {
        if m.isPaused || m.inMaintenance == true || m.status == MonitorStatus.maintenance { return .maintenance }
        switch m.status {
        case MonitorStatus.down: return .down
        case MonitorStatus.pending: return .degraded
        default: return .ok
        }
    }

    private var trailing: String {
        if m.isPaused { return L("monitors.paused") }
        if m.inMaintenance == true || m.status == MonitorStatus.maintenance { return L("monitors.maintenance") }
        if m.status == MonitorStatus.down { return L("monitors.down") }
        if let u = m.uptime24h { return L("monitors.uptime", String(format: "%.2f", u)) }
        if let p = m.lastPing { return L("monitors.ms", p) }
        return ""
    }

    var body: some View {
        HStack(spacing: 12) {
            StatusMark(tone: tone)
            Text(m.name).font(.body).lineLimit(1).truncationMode(.middle)
                .foregroundStyle(m.isPaused ? .secondary : .primary)
            Spacer(minLength: 8)
            Text(trailing).font(.subheadline.monospacedDigit())
                .foregroundStyle(tone == .down ? Theme.down : .secondary)
            if m.openIncidentId != nil {
                Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.tertiary)
            }
        }
        .frame(minHeight: 44)
        .padding(.horizontal, 14)
        .contentShape(Rectangle())
        .accessibilityElement(children: .combine)
    }
}

/// Satırları tek kartta, ince ayırıcılarla dizer; açık olayı olan satır olay ayrıntısına gider.
struct MonitorCard: View {
    var items: [MonitorItem]

    var body: some View {
        VStack(spacing: 0) {
            ForEach(Array(items.enumerated()), id: \.element.id) { i, m in
                if i > 0 { Divider().padding(.leading, 38) }
                if let id = m.openIncidentId {
                    NavigationLink(value: id) { MonitorRow(m: m) }.buttonStyle(.plain)
                } else {
                    MonitorRow(m: m)
                }
            }
        }
        .padding(.vertical, 4)
        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
    }
}

struct AllMonitorsView: View {
    @Environment(AppState.self) private var state
    @State private var query = ""

    private var items: [MonitorItem] {
        let all = MonitorOrder.sorted(state.monitors)
        let q = query.trimmingCharacters(in: .whitespaces)
        if q.isEmpty { return all }
        return all.filter { $0.name.localizedCaseInsensitiveContains(q) }
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 16) {
                if items.isEmpty {
                    Text(query.isEmpty ? L("monitors.empty") : L("monitors.noMatch"))
                        .font(.body).foregroundStyle(.secondary).padding(.top, 24)
                } else {
                    MonitorCard(items: items)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20)
            .padding(.vertical, 16)
        }
        .background(Theme.background)
        .refreshable { await state.refresh() }
        .searchable(text: $query, prompt: L("monitors.search"))
        .navigationTitle(L("monitors.title"))
        .navigationBarTitleDisplayMode(.inline)
    }
}
