import SwiftUI

struct StatusView: View {
    @Environment(AppState.self) private var state
    @State private var showMaintenance = false
    @Environment(\.horizontalSizeClass) private var hsc
    /// iPad regular genişlik: durum ekranı iki sütun, okunur genişlik 720 yerine 1080 (Fable 2. tur #5).
    private var wide: Bool { hsc == .regular && state.home?.dial != nil }

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 28) {
                    if let home = state.home, let dial = home.dial {
                        StatusV2(home: home, dial: dial, wide: wide,
                                 onMaintenance: state.canAct ? { showMaintenance = true } : nil)
                        if state.canAct, !wide { maintenanceButton }
                    } else if let home = state.home {
                        let sentence = StatusSentence.make(home: home, serverCount: state.servers.filter { !$0.isWaiting && !$0.isDisabled }.count)
                        header(sentence)
                        if !home.problemMonitors.isEmpty { monitorsSection(home) }
                        if !home.problemServers.isEmpty { serversSection(home) }
                        if sentence.severity == .calm { lastIncident }
                        monitorList(home)
                        if !home.maintenance.isEmpty { maintenanceSection(home) }
                        if sentence.severity == .calm { journal }
                        if state.canAct { maintenanceButton }
                        footer(home)
                    } else if state.loadFailed {
                        Text(L("load.failed")).font(.body).foregroundStyle(.secondary)
                        Button(L("load.retry")) { Task { await state.refresh() } }
                            .buttonStyle(ActionButtonStyle(prominent: false))
                    } else {
                        ProgressView().frame(maxWidth: .infinity).padding(.top, 80)
                    }
                }
                .frame(maxWidth: .infinity, alignment: .leading)
                .padding(.horizontal, wide ? 28 : 20)
                .frame(maxWidth: wide ? 1080 : 720).frame(maxWidth: .infinity)
                .padding(.vertical, 24)
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(state.home?.dial == nil ? (state.account?.panelName ?? "") : "")
            .toolbar(state.home?.dial == nil ? .automatic : .hidden, for: .navigationBar)
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: Int.self) { id in IncidentDetailView(incidentId: id) }
            .sheet(isPresented: $showMaintenance) { MaintenanceSheet() }
        }
    }

    // MARK: Durum cümlesi

    @ViewBuilder
    private func header(_ s: StatusSentence) -> some View {
        let tone: Tone = s.severity == .down ? .down : (s.severity == .degraded ? .degraded : .ok)
        HStack(alignment: .top, spacing: 12) {
            StatusMark(tone: tone, scale: 1.45).padding(.top, 15)
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(s.lines.enumerated()), id: \.offset) { _, line in
                    Text(Self.text(for: line))
                        .font(.system(size: 34, weight: .semibold))
                        .foregroundStyle(Self.lineColor(line, severity: s.severity))
                        .lineLimit(3)
                        .minimumScaleFactor(0.7)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
        }
    }

    static func lineColor(_ line: StatusSentence.Line, severity: StatusSentence.Severity = .calm) -> Color {
        switch line {
        case .monitorsDown: return Theme.down
        case .serversWarning: return Theme.degraded
        default: return .primary
        }
    }

    static func text(for line: StatusSentence.Line) -> String {
        switch line {
        case .empty: return L("sentence.empty")
        case .allOk(let m, let s):
            if s > 0 { return L("sentence.allOkBoth", m, s) }
            return m == 1 ? L("sentence.allOk.one") : L("sentence.allOk", m)
        case .monitorsDown(let n): return n == 1 ? L("sentence.down.one") : L("sentence.down", n)
        case .serversWarning(let n): return n == 1 ? L("sentence.warn.one") : L("sentence.warn", n)
        }
    }

    // MARK: Bölümler

    private func monitorsSection(_ home: Home) -> some View {
        VStack(alignment: .leading, spacing: 14) {
            SectionTitle(L("section.monitors"))
            ForEach(home.problemMonitors) { m in
                let inc = home.openIncidents.first { $0.id == m.openIncidentId }
                let row = VStack(alignment: .leading, spacing: 8) {
                    HStack(spacing: 10) {
                        StatusMark(tone: .down)
                        Text(m.name).font(.body.weight(.semibold)).lineLimit(2)
                        Spacer(minLength: 8)
                        if let inc {
                            Text(Fmt.duration(inc.duration(now: state.now)))
                                .font(.subheadline.monospacedDigit()).foregroundStyle(.secondary)
                        }
                    }
                    if let b = state.strips[m.id] { StripView(buckets: b) }
                    if let c = inc?.cause, !c.isEmpty {
                        Text(c).font(.footnote).foregroundStyle(.secondary).lineLimit(2)
                    }
                }
                .padding(14)
                .frame(maxWidth: .infinity, alignment: .leading)
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                if let id = m.openIncidentId {
                    NavigationLink(value: id) { row }.buttonStyle(.plain)
                } else {
                    row
                }
            }
            if home.problemMonitorsMore == true {
                Text(L("section.more")).font(.footnote).foregroundStyle(.secondary)
            }
        }
    }

    private func serversSection(_ home: Home) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(L("section.servers"))
            ForEach(home.problemServers) { s in
                HStack(spacing: 10) {
                    StatusMark(tone: s.state == "offline" ? .down : .degraded)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(s.name).font(.body.weight(.semibold))
                        Text(serverReason(s)).font(.subheadline).foregroundStyle(.secondary)
                    }
                    Spacer()
                }
                .padding(14)
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            }
        }
    }

    private func serverReason(_ s: ProblemServer) -> String {
        if s.state == "offline" || s.state == "unavailable" { return L("server.offline") }
        if let d = s.firingDetail, !d.isEmpty { return FiringAlert.text(names: d.map(\.metric), details: d, latest: state.servers.first { $0.id == s.id }?.latest) }
        if let full = state.servers.first(where: { $0.id == s.id }), !full.firingList.isEmpty { return full.firingText }
        return (s.firing ?? []).joined(separator: ", ")
    }

    private func maintenanceSection(_ home: Home) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(L("section.maintenance"))
            ForEach(home.maintenance) { m in
                HStack(spacing: 10) {
                    StatusMark(tone: .maintenance)
                    VStack(alignment: .leading, spacing: 2) {
                        Text(m.title).font(.body.weight(.semibold))
                        if let end = m.nextEnd, end > 0 {
                            Text(L("maint.until", Fmt.time(end))).font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                    Spacer()
                    if state.canAct {
                        Button(L("maint.end")) { Task { _ = await state.endMaintenance(m.id) } }
                            .font(.subheadline.weight(.semibold))
                            .frame(minWidth: 44, minHeight: 44)
                    }
                }
                .padding(.horizontal, 14)
                .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
            }
        }
    }

    // MARK: Sorunsuz ekran

    @ViewBuilder
    private var lastIncident: some View {
        if let last = state.incidents.filter({ !$0.isOpen }).max(by: { $0.resolvedAt < $1.resolvedAt }) {
            Text(L("last.event", Fmt.relative(last.resolvedAt, now: state.now)))
                .font(.subheadline).foregroundStyle(.secondary)
                .padding(.top, -12)
        }
    }

    private var recent: [Incident] {
        let from = state.now - 24 * 3600
        return Array(state.incidents.filter { $0.startedAt >= from }.sorted { $0.startedAt > $1.startedAt }.prefix(5))
    }

    @ViewBuilder
    private var journal: some View {
        if !recent.isEmpty {
            VStack(alignment: .leading, spacing: 12) {
                SectionTitle(L("journal.title"))
                ForEach(recent) { inc in
                    HStack(alignment: .firstTextBaseline, spacing: 14) {
                        Text(Fmt.time(inc.startedAt)).font(.subheadline.monospacedDigit()).foregroundStyle(.secondary)
                            .frame(minWidth: 52, alignment: .leading)
                        Text(journalText(inc)).font(.body).fixedSize(horizontal: false, vertical: true)
                    }
                    .accessibilityElement(children: .combine)
                }
            }
        }
    }

    private func journalText(_ inc: Incident) -> String {
        if inc.kind == "monitor" {
            return inc.isOpen ? L("journal.monitorOpen", inc.displayName)
                : L("journal.monitor", inc.displayName, Fmt.duration(inc.duration(now: state.now)))
        }
        if let c = inc.cause, !c.isEmpty { return "\(inc.displayName) \(c)" }
        return inc.displayName
    }

    /// İzleyiciler: sorunlu bölümde gösterilmeyenler kısa liste, fazlası "Tümü" ile tam listede.
    /// Eski panel listeyi vermezse yalnız sayı satırı kalır.
    private static let shortLimit = 8

    @ViewBuilder
    private func monitorList(_ home: Home) -> some View {
        let shownAbove = Set(home.problemMonitors.map(\.id))
        let rest = MonitorOrder.sorted(state.monitors.filter { !shownAbove.contains($0.id) })
        if rest.isEmpty {
            if !home.problemMonitors.isEmpty { othersLine(home) }
        } else {
            VStack(alignment: .leading, spacing: 14) {
                SectionTitle(home.problemMonitors.isEmpty ? L("monitors.title") : L("monitors.others"))
                MonitorCard(items: Array(rest.prefix(Self.shortLimit)))
                if state.monitors.count > Self.shortLimit || !shownAbove.isEmpty {
                    NavigationLink {
                        AllMonitorsView()
                    } label: {
                        HStack {
                            Text(L("monitors.all", state.monitors.count)).font(.body.weight(.semibold))
                            Spacer()
                            Image(systemName: "chevron.right").font(.footnote.weight(.semibold)).foregroundStyle(.tertiary)
                        }
                        .frame(minHeight: 44)
                        .padding(.horizontal, 14)
                        .background(Theme.surface, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                        .contentShape(Rectangle())
                    }
                    .buttonStyle(.plain)
                }
            }
        }
    }

    @ViewBuilder
    private func othersLine(_ home: Home) -> some View {
        let n = max(0, home.summary.up)
        if n > 0 {
            Text(n == 1 ? L("others.one") : L("others", n)).font(.subheadline).foregroundStyle(.secondary)
        }
    }

    private var maintenanceButton: some View {
        Button(L("maint.start")) { showMaintenance = true }
            .buttonStyle(ActionButtonStyle(prominent: false))
    }

    private func footer(_ home: Home) -> some View {
        VStack(alignment: .leading, spacing: 4) {
            if let u = home.summary.uptime24h {
                Text(L("footer.uptime", String(format: "%.2f", u))).monospacedDigit()
            }
            Text(L("footer.updated", Fmt.time(state.loadedAt ?? home.time)))
        }
        .font(.footnote).foregroundStyle(.secondary)
    }
}
