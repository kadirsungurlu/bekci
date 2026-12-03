import SwiftUI

struct IncidentsView: View {
    @Environment(AppState.self) private var state
    @State private var path: [Int] = []

    private var groups: [(title: String, items: [Incident])] {
        var order: [String] = []
        var map: [String: [Incident]] = [:]
        for i in state.incidents {
            let t = Fmt.dayTitle(i.startedAt, now: state.now)
            if map[t] == nil { order.append(t) }
            map[t, default: []].append(i)
        }
        return order.map { ($0, map[$0] ?? []) }
    }

    var body: some View {
        NavigationStack(path: $path) {
            Group {
                if state.incidents.isEmpty {
                    VStack(spacing: 10) {
                        StatusMark(tone: .ok)
                        Text(L("incidents.empty")).font(.title3.weight(.semibold))
                        Text(L("incidents.emptyHint")).font(.subheadline).foregroundStyle(.secondary)
                    }
                    .multilineTextAlignment(.center)
                    .frame(maxWidth: .infinity, maxHeight: .infinity)
                    .padding(32)
                } else {
                    List {
                        ForEach(groups, id: \.title) { g in
                            Section {
                                ForEach(g.items) { inc in row(inc) }
                            } header: {
                                Text(g.title).font(.subheadline.weight(.semibold)).textCase(nil)
                            }
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(L("tab.incidents"))
            .navigationDestination(for: Int.self) { id in IncidentDetailView(incidentId: id) }
        }
        // Bildirime dokunulunca olay ayrıntısı (PushManager).
        .onChange(of: state.openIncidentId, initial: true) { _, id in
            guard let id else { return }
            path = [id]
            state.openIncidentId = nil
        }
    }

    private func row(_ inc: Incident) -> some View {
        NavigationLink(value: inc.id) {
            HStack(alignment: .top, spacing: 12) {
                StatusMark(tone: tone(inc)).padding(.top, 5)
                VStack(alignment: .leading, spacing: 3) {
                    Text(inc.displayName).font(.body.weight(.semibold)).lineLimit(2)
                    if let c = inc.cause, !c.isEmpty {
                        Text(c).font(.subheadline).foregroundStyle(.secondary).lineLimit(2)
                    }
                    Text(meta(inc)).font(.footnote.monospacedDigit()).foregroundStyle(.secondary)
                }
            }
            .padding(.vertical, 4)
        }
        .swipeActions(edge: .leading, allowsFullSwipe: true) {
            if state.canAct && inc.isOpen {
                Button { Task { _ = await state.snooze(inc.id, minutes: 60) } } label: { Text(L("action.snooze")) }
                    .tint(Theme.maintenance)
            }
        }
        .swipeActions(edge: .trailing, allowsFullSwipe: true) {
            if state.canAct && inc.isOpen && !inc.isAcked {
                Button { Task { _ = await state.ack(inc.id) } } label: { Text(L("action.ack")) }
                    .tint(Theme.ink)
            }
        }
        .accessibilityElement(children: .combine)
    }

    private func tone(_ inc: Incident) -> Tone {
        if !inc.isOpen { return .ok }
        return inc.kind == "monitor" ? .down : .degraded
    }

    private func meta(_ inc: Incident) -> String {
        if inc.isOpen {
            var s = L("inc.open", Fmt.duration(inc.duration(now: state.now)))
            if inc.isAcked { s += " · " + L("inc.acked") }
            else if inc.isSnoozed(now: state.now) { s += " · " + L("inc.snoozed") }
            return s
        }
        return L("inc.resolved", Fmt.time(inc.startedAt), Fmt.duration(inc.duration(now: state.now)))
    }
}

struct IncidentDetailView: View {
    @Environment(AppState.self) private var state
    let incidentId: Int
    @State private var detail: IncidentDetail?
    @State private var failed = false
    @State private var busy = false
    @State private var actionFailed = false

    private var current: Incident? {
        state.incidents.first { $0.id == incidentId } ?? detail?.incident
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if let inc = current {
                    VStack(alignment: .leading, spacing: 10) {
                        HStack(spacing: 8) {
                            StatusMark(tone: inc.isOpen ? (inc.kind == "monitor" ? .down : .degraded) : .ok)
                            Text(inc.isOpen ? L("detail.open") : L("detail.resolved"))
                                .font(.subheadline.weight(.medium)).foregroundStyle(.secondary)
                        }
                        Text(inc.displayName).font(.title.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
                        if let c = inc.cause, !c.isEmpty { Text(c).font(.body).foregroundStyle(.secondary) }
                        Text(L("detail.duration", Fmt.duration(inc.duration(now: state.now)), Fmt.time(inc.startedAt)))
                            .font(.subheadline.monospacedDigit()).foregroundStyle(.secondary)
                        if inc.isAcked { Text(L("detail.ackedBy", inc.ackedBy ?? "-")).font(.subheadline).foregroundStyle(.secondary) }
                        else if inc.isSnoozed(now: state.now) { Text(L("detail.snoozedUntil", Fmt.time(inc.snoozedUntil ?? 0))).font(.subheadline).foregroundStyle(.secondary) }
                    }
                    if let d = detail {
                        if let m = d.monitor, let t = m.target, !t.isEmpty {
                            VStack(alignment: .leading, spacing: 4) {
                                SectionTitle(L("detail.target"))
                                Text(t).font(.body).foregroundStyle(.secondary).textSelection(.enabled)
                            }
                        }
                        if let locs = d.locations, !locs.isEmpty {
                            VStack(alignment: .leading, spacing: 8) {
                                SectionTitle(L("detail.locations"))
                                ForEach(locs) { l in
                                    HStack(spacing: 10) {
                                        StatusMark(tone: l.status == "down" ? .down : .ok)
                                        Text(l.name).font(.body)
                                        Spacer()
                                        if let msg = l.message, !msg.isEmpty {
                                            Text(msg).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                                        }
                                    }
                                    .accessibilityElement(children: .combine)
                                }
                            }
                        }
                        if let ev = d.events, !ev.isEmpty {
                            VStack(alignment: .leading, spacing: 10) {
                                SectionTitle(L("detail.timeline"))
                                ForEach(ev) { e in
                                    HStack(alignment: .firstTextBaseline, spacing: 12) {
                                        Text(Fmt.time(e.time)).font(.footnote.monospacedDigit()).foregroundStyle(.secondary)
                                            .frame(width: 56, alignment: .leading)
                                        VStack(alignment: .leading, spacing: 1) {
                                            Text(L("event." + e.kind)).font(.subheadline.weight(.medium))
                                            if let m = e.message, !m.isEmpty {
                                                Text(m).font(.footnote).foregroundStyle(.secondary)
                                            }
                                        }
                                    }
                                    .accessibilityElement(children: .combine)
                                }
                            }
                        }
                    } else if failed {
                        Text(L("load.failed")).foregroundStyle(.secondary)
                    } else {
                        ProgressView()
                    }
                    if actionFailed { Text(L("err.action")).font(.subheadline).foregroundStyle(Theme.down) }
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(20)
        }
        .background(Theme.background)
        .navigationBarTitleDisplayMode(.inline)
        .safeAreaInset(edge: .bottom) { actionBar }
        .task { await load() }
    }

    @ViewBuilder
    private var actionBar: some View {
        if let inc = current, inc.isOpen, state.canAct {
            HStack(spacing: 12) {
                Button(L("action.snooze1h")) { run { await state.snooze(inc.id, minutes: 60) } }
                    .buttonStyle(ActionButtonStyle(prominent: false))
                Button(L("action.ack")) { run { await state.ack(inc.id) } }
                    .buttonStyle(ActionButtonStyle(prominent: true))
                    .disabled(inc.isAcked)
            }
            .disabled(busy)
            .padding(.horizontal, 20).padding(.vertical, 12)
            .background(.bar)
        }
    }

    private func run(_ op: @escaping () async -> Bool) {
        busy = true
        actionFailed = false
        Task {
            let ok = await op()
            busy = false
            if ok { await load() } else { actionFailed = true }
        }
    }

    private func load() async {
        if let d = await state.detail(incidentId) { detail = d; failed = false } else if detail == nil { failed = true }
    }
}
