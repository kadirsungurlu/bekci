import SwiftUI

struct StatusView: View {
    @Environment(AppState.self) private var state
    @State private var showMaintenance = false

    var body: some View {
        NavigationStack {
            ScrollView {
                VStack(alignment: .leading, spacing: 28) {
                    if let home = state.home {
                        let sentence = StatusSentence.make(home: home, serverCount: state.servers.count)
                        header(sentence)
                        if !home.problemMonitors.isEmpty { monitorsSection(home) }
                        if !home.problemServers.isEmpty { serversSection(home) }
                        if !home.maintenance.isEmpty { maintenanceSection(home) }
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
                .padding(.horizontal, 20)
                .padding(.vertical, 24)
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(state.account?.panelName ?? "")
            .navigationBarTitleDisplayMode(.inline)
            .navigationDestination(for: Int.self) { id in IncidentDetailView(incidentId: id) }
            .sheet(isPresented: $showMaintenance) { MaintenanceSheet() }
        }
    }

    // MARK: Durum cümlesi

    @ViewBuilder
    private func header(_ s: StatusSentence) -> some View {
        let tone: Tone = s.severity == .down ? .down : (s.severity == .degraded ? .degraded : .ok)
        VStack(alignment: .leading, spacing: 14) {
            HStack(spacing: 8) {
                StatusMark(tone: tone)
                Text(label(for: s.severity)).font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
            }
            VStack(alignment: .leading, spacing: 4) {
                ForEach(Array(s.lines.enumerated()), id: \.offset) { _, line in
                    Text(text(for: line))
                        .font(.system(size: 34, weight: .semibold))
                        .foregroundStyle(lineColor(line, severity: s.severity))
                        .lineLimit(3)
                        .minimumScaleFactor(0.7)
                        .fixedSize(horizontal: false, vertical: true)
                }
            }
            .accessibilityElement(children: .combine)
            .accessibilityAddTraits(.isHeader)
        }
    }

    private func label(for sev: StatusSentence.Severity) -> String {
        switch sev {
        case .down: return L("status.down")
        case .degraded: return L("status.degraded")
        case .calm: return L("status.calm")
        }
    }

    private func lineColor(_ line: StatusSentence.Line, severity: StatusSentence.Severity) -> Color {
        switch line {
        case .monitorsDown: return Theme.down
        case .serversWarning: return Theme.degraded
        default: return .primary
        }
    }

    private func text(for line: StatusSentence.Line) -> String {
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
                        Text(serverReason(s)).font(.footnote).foregroundStyle(.secondary)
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
