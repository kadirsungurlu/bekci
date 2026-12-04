import SwiftUI

/// Olaylar (MOBIL-TASARIM-2, taslak "Olaylar"): üstte 30 günün kesinti dakikası, açık olaylar üstte,
/// kapananlar gün gruplarıyla; satırda süre cetveli; kaydırarak onayla/ertele.
struct IncidentsView: View {
    @Environment(AppState.self) private var state
    @State private var path: [Int] = []
    @State private var showNew = false

    private var open: [Incident] { state.incidents.filter(\.isOpen) }

    private var closedGroups: [(title: String, items: [Incident])] {
        var order: [String] = []
        var map: [String: [Incident]] = [:]
        for i in state.incidents where !i.isOpen {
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
                        Section { summary }
                        if !open.isEmpty {
                            Section {
                                ForEach(open) { row($0) }
                            } header: { header(L("incidents.open")) }
                        }
                        ForEach(closedGroups, id: \.title) { g in
                            Section {
                                ForEach(g.items) { row($0) }
                            } header: { header(g.title) }
                        }
                    }
                    .listStyle(.insetGrouped)
                }
            }
            .background(Theme.background)
            .refreshable { await state.refresh() }
            .navigationTitle(L("tab.incidents"))
            .toolbar {
                // Elle olay (536): panel bildirmiyorsa ya da yönetim yetkisi yoksa gizli.
                if state.canManageIncidents {
                    ToolbarItem(placement: .topBarTrailing) {
                        Button { showNew = true } label: { Image(systemName: "plus") }
                            .accessibilityLabel(L("incidents.new"))
                            .accessibilityIdentifier("incidents.new")
                    }
                }
            }
            .navigationDestination(for: Int.self) { id in IncidentDetailView(incidentId: id) }
        }
        .sheet(isPresented: $showNew) {
            IncidentFormSheet(onCreated: { id in path = [id] })
        }
        // Bildirime dokunulunca olay ayrıntısı (PushManager).
        .onChange(of: state.openIncidentId, initial: true) { _, id in
            guard let id else { return }
            path = [id]
            state.openIncidentId = nil
        }
    }

    private func header(_ t: String) -> some View {
        Text(t).font(.subheadline.weight(.semibold)).textCase(nil)
    }

    // MARK: 30 gün

    private var summary: some View {
        let o = OutageStats(incidents: state.incidents, now: state.now)
        return VStack(alignment: .leading, spacing: 14) {
            Text(o.count == 0 ? L("incidents.sum30.none")
                 : L("incidents.sum30", o.count, Fmt.duration(Int(o.minutes.reduce(0, +) * 60))))
                .font(.title3.weight(.semibold))
                .fixedSize(horizontal: false, vertical: true)
            OutageBars(minutes: o.minutes, days: o.days, accessibilityText: o.sentence)
        }
        .padding(.vertical, 6)
    }

    // MARK: Satır

    private func row(_ inc: Incident) -> some View {
        let dur = inc.duration(now: state.now)
        let red = inc.isOpen && inc.kind == "monitor"
        return NavigationLink(value: inc.id) {
            HStack(alignment: .top, spacing: 12) {
                StatusMark(tone: Self.tone(inc)).padding(.top, 5)
                VStack(alignment: .leading, spacing: 4) {
                    HStack(alignment: .firstTextBaseline, spacing: 8) {
                        Text(inc.displayName).font(inc.isOpen ? .body.weight(.semibold) : .body).lineLimit(2)
                        Spacer(minLength: 6)
                        Text(Fmt.duration(dur))
                            .font(inc.isOpen ? .subheadline.weight(.semibold).monospacedDigit() : .subheadline.monospacedDigit())
                            .foregroundStyle(inc.isOpen ? (red ? Theme.down : Theme.degraded) : .secondary)
                    }
                    HStack(spacing: 10) {
                        Text(caption(inc)).font(.footnote).foregroundStyle(.secondary).lineLimit(1)
                            .frame(maxWidth: .infinity, alignment: .leading)
                        DurationRuler(minutes: Double(dur) / 60, open: red,
                                      accessibilityText: L("inc.a11y.duration", Fmt.duration(dur)))
                    }
                }
            }
            .padding(.vertical, 3)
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
        .accessibilityHint(inc.isOpen && state.canAct ? L("inc.a11y.swipe") : "")
    }

    static func tone(_ inc: Incident) -> Tone {
        if inc.isManual { return IncidentText.impactTone(inc.severity) }
        return inc.kind == "monitor" ? .down : .degraded
    }

    private func caption(_ inc: Incident) -> String {
        var parts: [String] = []
        // Elle olayda panel başlığı cause'a da yazar: satırda etki ve son aşama gösterilir.
        if inc.isManual {
            parts.append(IncidentText.impact(inc.severity))
            if let st = inc.state, !st.isEmpty, inc.isOpen { parts.append(IncidentText.state(st)) }
        } else if let c = inc.cause, !c.isEmpty { parts.append(c) }
        if inc.isAcked { parts.append(L("inc.ackedByShort", inc.ackedBy ?? "-")) }
        else if inc.isOpen && inc.isSnoozed(now: state.now) { parts.append(L("inc.snoozed")) }
        if !inc.isOpen { parts.append(Fmt.time(inc.startedAt)) }
        return parts.joined(separator: ", ")
    }
}

/// Son 30 günün gün başına kesinti dakikası (istemcide started_at/resolved_at ile).
struct OutageStats {
    var days: [Date] = []
    var minutes: [Double] = []
    var count = 0

    init(incidents: [Incident], now: Int) {
        let cal = Calendar.current
        let today = cal.startOfDay(for: Date(timeIntervalSince1970: TimeInterval(now)))
        days = (0..<30).reversed().compactMap { cal.date(byAdding: .day, value: -$0, to: today) }
        minutes = Array(repeating: 0, count: 30)
        guard let first = days.first else { return }
        let from = Int(first.timeIntervalSince1970)
        for inc in incidents {
            let end = inc.isOpen ? now : inc.resolvedAt
            guard end > from else { continue }
            count += 1
            for (i, d) in days.enumerated() {
                let a = Int(d.timeIntervalSince1970)
                let b = Int((cal.date(byAdding: .day, value: 1, to: d) ?? d).timeIntervalSince1970)
                let ov = min(end, b) - max(inc.startedAt, a)
                if ov > 0 { minutes[i] += Double(ov) / 60 }
            }
        }
    }

    var sentence: String {
        let bad = minutes.filter { $0 > 0 }.count
        guard let mx = minutes.indices.max(by: { minutes[$0] < minutes[$1] }), minutes[mx] > 0 else {
            return L("incidents.a11y.none")
        }
        return L("incidents.a11y.bars", bad, Fmt.duration(Int(minutes[mx] * 60)),
                 days[mx].formatted(.dateTime.day().month(.wide)))
    }
}

struct IncidentDetailView: View {
    @Environment(AppState.self) private var state
    let incidentId: Int
    @State private var detail: IncidentDetail?
    @State private var window: IncidentWindow?
    @State private var failed = false
    @State private var busy = false
    @State private var actionFailed = false
    @State private var showEdit = false
    @State private var updateState: String?
    @State private var deleted = false
    @Environment(\.dismiss) private var dismiss

    private var current: Incident? {
        state.incidents.first { $0.id == incidentId } ?? detail?.incident
    }

    var body: some View {
        ScrollView {
            VStack(alignment: .leading, spacing: 24) {
                if let inc = current {
                    head(inc)
                    if let w = window, !w.points.isEmpty {
                        VStack(alignment: .leading, spacing: 16) {
                            ResponseChart(points: w.points, bands: w.bands, p95: nil, p95Label: nil, hourly: true,
                                          accessibilityText: w.sentence, marks: w.marks, height: 150)
                            if let m = w.medianBefore {
                                Text(L("incident.before", ResponseChart.msLabel(m))).font(.subheadline).foregroundStyle(.secondary)
                                    .fixedSize(horizontal: false, vertical: true)
                            }
                        }
                    }
                    if let d = detail {
                        if inc.isManual { ManualIncidentInfo(incident: inc, affected: d.affected ?? []) }
                        if inc.isManual || !(d.updates ?? []).isEmpty { IncidentUpdatesList(updates: d.updates ?? []) }
                        if let locs = d.locations, !locs.isEmpty { locations(locs) }
                        if let ev = d.events, !ev.isEmpty { timeline(ev) }
                        if let m = d.monitor, let t = m.target, !t.isEmpty {
                            VStack(alignment: .leading, spacing: 4) {
                                SectionTitle(L("detail.target"))
                                Text(t).font(.body).foregroundStyle(.secondary).textSelection(.enabled)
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
        .toolbar(.hidden, for: .tabBar)
        .toolbar {
            if let inc = current, inc.isManual, state.canManageIncidents {
                ToolbarItem(placement: .topBarTrailing) {
                    Menu {
                        Button { showEdit = true } label: { Label(L("mi.edit"), systemImage: "pencil") }
                        Button(role: .destructive) {
                            state.confirmDeleteIncident(inc) { deleted = true }
                        } label: { Label(L("mi.delete"), systemImage: "trash") }
                    } label: { Image(systemName: "ellipsis.circle") }
                    .accessibilityLabel(L("mi.more"))
                }
            }
        }
        .sheet(isPresented: $showEdit, onDismiss: { Task { await load() } }) {
            if let inc = current {
                IncidentFormSheet(editing: inc, editingAffected: (detail?.affected ?? []).map(\.id))
            }
        }
        .sheet(item: Binding(get: { updateState.map { UpdateTarget(state: $0) } }, set: { updateState = $0?.state })) { t in
            if let inc = current {
                IncidentUpdateSheet(incident: inc, initialState: t.state) { Task { await load() } }
            }
        }
        .onChange(of: deleted) { _, d in if d { dismiss() } }
        .task { await load() }
    }

    private struct UpdateTarget: Identifiable {
        var state: String
        var id: String { state }
    }

    private func head(_ inc: Incident) -> some View {
        let dur = Fmt.duration(inc.duration(now: state.now))
        let color: Color = inc.isOpen ? (IncidentsView.tone(inc) == .down ? Theme.down : Theme.degraded) : .secondary
        return VStack(alignment: .leading, spacing: 6) {
            HStack(spacing: 8) {
                StatusMark(tone: inc.isOpen ? IncidentsView.tone(inc) : .ok)
                Text(inc.isOpen ? L("detail.openFor", dur) : L("detail.resolvedAfter", dur))
                    .font(.subheadline.weight(.semibold)).foregroundStyle(color)
            }
            Text(inc.displayName).font(.title.weight(.semibold)).fixedSize(horizontal: false, vertical: true)
            Text(startLine(inc)).font(.subheadline).foregroundStyle(.secondary)
                .fixedSize(horizontal: false, vertical: true)
            if inc.isAcked { Text(L("detail.ackedBy", inc.ackedBy ?? "-")).font(.subheadline).foregroundStyle(.secondary) }
            else if inc.isSnoozed(now: state.now) { Text(L("detail.snoozedUntil", Fmt.time(inc.snoozedUntil ?? 0))).font(.subheadline).foregroundStyle(.secondary) }
        }
        .accessibilityElement(children: .combine)
    }

    private func startLine(_ inc: Incident) -> String {
        let start = L("detail.startedAt", Fmt.time(inc.startedAt))
        guard !inc.isManual, let c = inc.cause, !c.isEmpty else { return start }
        return c + ", " + start
    }

    private func locations(_ locs: [IncidentLocation]) -> some View {
        VStack(alignment: .leading, spacing: 10) {
            SectionTitle(L("detail.locations"))
            VStack(spacing: 0) {
                ForEach(Array(locs.enumerated()), id: \.element.id) { i, l in
                    HStack(spacing: 10) {
                        StatusMark(tone: l.status == "down" ? .down : .ok)
                        Text(l.name).font(.body)
                        Spacer(minLength: 8)
                        if let msg = l.message, !msg.isEmpty {
                            Text(msg).font(.subheadline).foregroundStyle(.secondary).lineLimit(1)
                        }
                    }
                    .padding(.horizontal, 14).padding(.vertical, 11)
                    .accessibilityElement(children: .combine)
                    if i < locs.count - 1 { Divider().padding(.leading, 14) }
                }
            }
            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12))
        }
    }

    private func timeline(_ ev: [IncidentEvent]) -> some View {
        VStack(alignment: .leading, spacing: 12) {
            SectionTitle(L("detail.timeline"))
            ForEach(ev) { e in
                HStack(alignment: .firstTextBaseline, spacing: 12) {
                    Text(Fmt.time(e.time)).font(.footnote.monospacedDigit()).foregroundStyle(.secondary)
                        .frame(minWidth: 48, alignment: .leading)
                    VStack(alignment: .leading, spacing: 1) {
                        Text(L("event." + e.kind)).font(.subheadline.weight(.medium))
                            .foregroundStyle(e.kind == "down" ? Theme.down : Theme.ink)
                        if let m = e.message, !m.isEmpty {
                            Text(m).font(.footnote).foregroundStyle(.secondary)
                        }
                    }
                }
                .accessibilityElement(children: .combine)
            }
        }
    }

    @ViewBuilder
    private var actionBar: some View {
        if let inc = current, inc.isManual {
            // Elle olay: onay/erteleme yok; güncelleme yaz ve kapat (yönetim düzeyi).
            if state.canManageIncidents {
                HStack(spacing: 12) {
                    Button(L("mi.update")) { updateState = inc.isOpen ? (inc.state ?? "investigating") : "investigating" }
                        .accessibilityIdentifier("mi.update")
                        .buttonStyle(ActionButtonStyle(prominent: !inc.isOpen))
                    if inc.isOpen {
                        Button(L("mi.close")) { updateState = "resolved" }
                            .buttonStyle(ActionButtonStyle(prominent: true))
                    }
                }
                .padding(.horizontal, 20).padding(.vertical, 12)
                .background(.bar)
            }
        } else if let inc = current, inc.isOpen, state.canAct {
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
        if window == nil, let inc = current ?? detail?.incident { window = await IncidentWindow.load(inc, events: detail?.events, state: state) }
    }
}

/// Olay penceresi: başlangıçtan 45 dk önce ile şimdi (kapanmışsa bitişten 45 dk sonra) arası yanıt süresi.
struct IncidentWindow {
    var points: [ResponsePoint] = []
    var bands: [DownBand] = []
    var marks: [ChartEventMark] = []
    var medianBefore: Int?
    var sentence = ""

    @MainActor
    static func load(_ inc: Incident, events: [IncidentEvent]?, state: AppState) async -> IncidentWindow? {
        guard let mid = inc.monitorId, mid > 0, let api = state.api else { return nil }
        let now = state.now
        let from = inc.startedAt - 45 * 60
        let to = inc.isOpen ? now : min(now, inc.resolvedAt + 45 * 60)
        var raw: [(t: Int, ms: Int?, down: Bool)] = []
        if now - from <= 24 * 3600 {
            guard let pts = try? await api.series24h(monitorId: mid) else { return nil }
            raw = pts.filter { $0.t >= from && $0.t <= to }.map {
                ($0.t, ($0.s == MonitorStatus.up && ($0.p ?? -1) >= 0) ? $0.p : nil, $0.s == MonitorStatus.down)
            }
        } else if now - from <= 7 * 86400 {
            // Eski olay: saatlik kovalar, pencere birkaç saat genişler.
            guard let h = try? await api.seriesHourly(monitorId: mid, range: "7d") else { return nil }
            raw = h.points.filter { $0.t >= from - 6 * 3600 && $0.t <= to + 6 * 3600 }.map {
                ($0.t, $0.ping >= 0 ? $0.ping : nil, $0.down > 0)
            }
        } else {
            return nil
        }
        var w = IncidentWindow()
        var seg = 0, prevNil = true
        for (i, r) in raw.enumerated() {
            if r.ms == nil { if !prevNil { seg += 1 }; prevNil = true } else { prevNil = false }
            w.points.append(ResponsePoint(id: i, date: Date(timeIntervalSince1970: TimeInterval(r.t)), ms: r.ms, down: r.down, segment: seg))
        }
        w.bands = [DownBand(id: 0, start: Date(timeIntervalSince1970: TimeInterval(inc.startedAt)),
                            end: Date(timeIntervalSince1970: TimeInterval(inc.isOpen ? now : inc.resolvedAt)))]
        if let n = events?.filter({ $0.kind == "notify" }).map(\.time).min() {
            w.marks = [ChartEventMark(id: 0, date: Date(timeIntervalSince1970: TimeInterval(n)), label: L("chart.notified"))]
        }
        let before = raw.filter { $0.t < inc.startedAt }.compactMap(\.ms).sorted()
        if !before.isEmpty { w.medianBefore = before[before.count / 2] }
        let vals = raw.compactMap(\.ms)
        if let lo = vals.min(), let hi = vals.max() {
            w.sentence = L("incident.a11y.window", lo, hi)
        }
        return w
    }
}
