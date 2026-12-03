import SwiftUI

/// Daha fazla > Bakım (MOBIL-TASARIM-2 3.1 Bakım): süren, planlı, biten; satırda 24 saatlik şerit.
/// Okuma ve duraklat/sürdür/bitir müdahale düzeyinde; planla, düzenle, sil yönetim düzeyinde (features.mobile_manage).
struct MaintenanceListView: View {
    @Environment(AppState.self) private var state
    @State private var items: [Maintenance]?
    @State private var failed = false
    @State private var form: MaintFormRequest?
    @State private var quick = false

    private var mapi: MaintenanceAPI? { state.api as? MaintenanceAPI }
    private var canPlan: Bool { state.canManage && state.features?.mobileManage == true }

    var body: some View {
        List {
            if state.canAct, state.features?.quickMaintenance != false {
                Section {
                    Button { quick = true } label: {
                        Label(L("maint.start"), systemImage: "wrench.and.screwdriver").font(.body)
                    }
                }
            }
            if let items {
                let ongoing = items.filter(\.isOngoing).sorted { ($0.nextEnd ?? 0) < ($1.nextEnd ?? 0) }
                let planned = items.filter { !$0.isOngoing && !$0.isEnded }
                    .sorted { ($0.active ? 0 : 1, $0.nextStart ?? .max) < ($1.active ? 0 : 1, $1.nextStart ?? .max) }
                let ended = items.filter(\.isEnded).sorted { $0.id > $1.id }.prefix(10)
                if items.isEmpty {
                    Section { Text(L("maint.empty")).font(.body).foregroundStyle(.secondary) }
                }
                group(L("maint.group.ongoing"), ongoing)
                group(L("maint.group.planned"), planned)
                group(L("maint.group.ended"), Array(ended))
            } else if failed {
                Section { Text(L("err.network")).foregroundStyle(.secondary) }
            } else {
                Section { HStack { Spacer(); ProgressView(); Spacer() } }
            }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.maint"))
        .navigationBarTitleDisplayMode(.inline)
        .toolbar {
            if canPlan {
                ToolbarItem(placement: .primaryAction) {
                    Button(L("maint.plan")) { form = MaintFormRequest(existing: nil, others: items ?? []) }
                        .accessibilityIdentifier("maint.plan")
                }
            }
        }
        .refreshable { await load() }
        .task { await load() }
        .sheet(item: $form) { r in
            MaintenanceFormView(existing: r.existing, others: r.others) { await load() }
        }
        .sheet(isPresented: $quick, onDismiss: { Task { await load() } }) { MaintenanceSheet() }
    }

    @ViewBuilder
    private func group(_ title: String, _ list: [Maintenance]) -> some View {
        if !list.isEmpty {
            Section(title) {
                ForEach(list) { m in
                    NavigationLink {
                        MaintenanceDetailView(m: m, others: items ?? []) { await load() }
                    } label: {
                        MaintenanceRow(m: m, now: state.now)
                    }
                }
            }
        }
    }

    private func load() async {
        guard let mapi else { failed = true; return }
        do {
            items = try await mapi.maintenances()
            failed = false
        } catch {
            if items == nil { failed = true }
        }
    }
}

struct MaintFormRequest: Identifiable {
    let id = UUID()
    var existing: Maintenance?
    var others: [Maintenance]
}

struct MaintenanceRow: View {
    var m: Maintenance
    var now: Int

    var body: some View {
        VStack(alignment: .leading, spacing: 8) {
            HStack(alignment: .firstTextBaseline, spacing: 10) {
                StatusMark(tone: m.isOngoing ? .maintenance : .idle)
                VStack(alignment: .leading, spacing: 2) {
                    Text(m.title).font(.body).foregroundStyle(Theme.ink)
                    Text(MaintText.schedule(m, now: now)).font(.subheadline).foregroundStyle(.secondary)
                }
                Spacer(minLength: 8)
                Text(MaintText.state(m, now: now)).font(.subheadline)
                    .foregroundStyle(m.isOngoing ? Theme.maintenance : .secondary)
                    .multilineTextAlignment(.trailing)
            }
            if let b = MaintText.block(m, now: now) {
                TimeStrip(blocks: [b], now: now, height: 8, accessibilityText: MaintText.stripLabel(m, now: now))
                    .padding(.leading, 21)
            }
        }
        .padding(.vertical, 4)
        .accessibilityElement(children: .combine)
    }
}

/// Bakım metinleri: zamanlama, durum, şerit bloğu.
enum MaintText {
    static func schedule(_ m: Maintenance, now: Int) -> String {
        let tz = m.tz
        switch m.strategy {
        case Maintenance.Strategy.once:
            guard let s = MaintTime.parseLocal(m.start, tz: tz), let e = MaintTime.parseLocal(m.end, tz: tz) else { return "" }
            var cal = Calendar(identifier: .gregorian); cal.timeZone = tz
            let sameDay = cal.isDate(Date(timeIntervalSince1970: TimeInterval(s)), inSameDayAs: Date(timeIntervalSince1970: TimeInterval(e)))
            return MaintTime.dayTime(s, tz: tz, now: now) + " – " + (sameDay ? MaintTime.time(e, tz: tz) : MaintTime.dayTime(e, tz: tz, now: now))
        case Maintenance.Strategy.weekly:
            let days = MaintTime.weekOrder.filter { (m.weekdays ?? []).contains($0) }.map(MaintTime.weekdayName)
            return L("maint.weeklyText", days.joined(separator: ", "), m.startTime ?? "", m.endTime ?? "")
        case Maintenance.Strategy.daily:
            return L("maint.dailyText", m.startTime ?? "", m.endTime ?? "")
        case Maintenance.Strategy.cron:
            return L("maint.cronText", m.cron ?? "", Fmt.duration((m.durationMinutes ?? 0) * 60))
        default:
            return L("maint.manualText")
        }
    }

    static func strategyName(_ m: Maintenance) -> String {
        switch m.strategy {
        case Maintenance.Strategy.once: return L("maint.repeat.none")
        case Maintenance.Strategy.weekly: return L("maint.repeat.weekly")
        case Maintenance.Strategy.daily: return L("maint.repeat.daily")
        case Maintenance.Strategy.cron: return L("maint.repeat.cron")
        default: return L("maint.repeat.manual")
        }
    }

    static func state(_ m: Maintenance, now: Int) -> String {
        if !m.active { return L("maint.state.paused") }
        if m.isEnded { return L("maint.state.ended") }
        if m.isOngoing, let e = m.nextEnd, e > now { return L("maint.state.left", Fmt.duration(e - now)) }
        if m.isOngoing { return L("maint.state.ongoing") }
        if let s = m.nextStart, s > now { return L("maint.state.in", Fmt.duration(s - now)) }
        return ""
    }

    /// Önümüzdeki 24 saatteki pencere; yoksa nil.
    static func block(_ m: Maintenance, now: Int) -> TimeStrip.Block? {
        guard m.active, !m.isEnded, let s = m.nextStart, let e = m.nextEnd, s > 0, e > now, s < now + 86400 else { return nil }
        return TimeStrip.Block(start: s, end: e, ongoing: m.isOngoing)
    }

    static func stripLabel(_ m: Maintenance, now: Int) -> String {
        guard let s = m.nextStart, let e = m.nextEnd else { return "" }
        return L("maint.stripA11y", MaintTime.dayTime(s, tz: m.tz, now: now), MaintTime.dayTime(e, tz: m.tz, now: now))
    }
}

/// Bakım hedefi: izleyici ya da sunucu (işaret + ad + tür).
struct MaintTarget: Identifiable, Hashable {
    enum Kind: Hashable { case monitor, server }
    var kind: Kind
    var id: Int
    var name: String
    var type: String
    var tone: Tone
    var key: String { (kind == .monitor ? "m" : "s") + "\(id)" }

    /// Uygulamanın bildiği izleyiciler (home monitors[] ya da /api/monitors) ve sunucular.
    @MainActor static func catalog(_ state: AppState) -> (monitors: [MaintTarget], servers: [MaintTarget]) {
        var mons: [MaintTarget]
        if let hm = state.home?.monitors, !hm.isEmpty {
            mons = hm.map { MaintTarget(kind: .monitor, id: $0.id, name: $0.name, type: typeLabel($0.type), tone: $0.tone) }
        } else {
            mons = state.monitors.map { m in
                let tone: Tone = m.active == false ? .idle : (m.status == MonitorStatus.down ? .down : .ok)
                return MaintTarget(kind: .monitor, id: m.id, name: m.name, type: typeLabel(m.type), tone: tone)
            }
        }
        mons.sort { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
        let srv = state.servers.map { MaintTarget(kind: .server, id: $0.id, name: $0.name, type: L("maint.kind.server"), tone: $0.tone) }
            .sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
        return (mons, srv)
    }

    static func typeLabel(_ t: String?) -> String {
        guard let t, !t.isEmpty else { return "" }
        return t.count <= 5 ? t.uppercased() : t.capitalized
    }
}

struct MaintTargetRow: View {
    var t: MaintTarget
    var body: some View {
        HStack(spacing: 10) {
            StatusMark(tone: t.tone)
            Text(t.name).font(.body).lineLimit(1)
            Spacer(minLength: 8)
            Text(t.type).font(.subheadline).foregroundStyle(.secondary)
        }
        .accessibilityElement(children: .combine)
    }
}

/// Bakım ayrıntısı: zamanlama, hedefler; duraklat, sürdür, bitir (müdahale), düzenle ve sil (yönetim).
struct MaintenanceDetailView: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    @State var m: Maintenance
    var others: [Maintenance]
    var onChange: () async -> Void
    @State private var busy = false
    @State private var error: String?
    @State private var form: MaintFormRequest?

    init(m: Maintenance, others: [Maintenance], onChange: @escaping () async -> Void) {
        _m = State(initialValue: m)
        self.others = others
        self.onChange = onChange
    }

    private var mapi: MaintenanceAPI? { state.api as? MaintenanceAPI }
    private var canPlan: Bool { state.canManage && state.features?.mobileManage == true }

    var body: some View {
        List {
            Section {
                VStack(alignment: .leading, spacing: 10) {
                    HStack(spacing: 10) {
                        StatusMark(tone: m.isOngoing ? .maintenance : .idle, scale: 1.3)
                        Text(MaintText.state(m, now: state.now).isEmpty ? L("maint.state.planned") : MaintText.state(m, now: state.now))
                            .font(.subheadline.weight(.semibold)).foregroundStyle(m.isOngoing ? Theme.maintenance : .secondary)
                    }
                    Text(m.title).font(.title2.weight(.semibold)).accessibilityAddTraits(.isHeader)
                    if let d = m.description, !d.isEmpty { Text(d).font(.body).foregroundStyle(.secondary) }
                    if let b = MaintText.block(m, now: state.now) {
                        TimeStrip(blocks: [b], now: state.now, height: 12, accessibilityText: MaintText.stripLabel(m, now: state.now))
                        HStack {
                            Text(L("maint.strip.now")); Spacer(); Text(MaintTime.time(state.now + 86400, tz: m.tz))
                        }
                        .font(.caption).foregroundStyle(.secondary).accessibilityHidden(true)
                    }
                }
                .padding(.vertical, 4)
            }
            Section(L("maint.when")) {
                LabeledContent(L("maint.schedule"), value: MaintText.schedule(m, now: state.now))
                LabeledContent(L("maint.repeat"), value: MaintText.strategyName(m))
                if m.tz.identifier != TimeZone.current.identifier {
                    LabeledContent(L("maint.timezone"), value: m.tz.identifier)
                }
            }
            Section(L("maint.targets")) {
                targetRows
            }
            if state.canAct, !m.isEnded {
                Section {
                    if m.active {
                        actionButton(L("maint.pause")) { try await $0.pauseMaintenance(id: m.id) }
                    } else {
                        actionButton(L("maint.resume")) { try await $0.resumeMaintenance(id: m.id) }
                    }
                    if m.isOngoing {
                        actionButton(L("maint.endNow")) { try await $0.endMaintenance(id: m.id) }
                    }
                }
            }
            if canPlan {
                Section {
                    Button(L("maint.edit")) { form = MaintFormRequest(existing: m, others: others) }
                    Button(L("maint.delete"), role: .destructive) { confirmDelete() }
                }
            }
            if let error {
                Section { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
            }
            Section { EmptyView() } footer: { Text(L("maint.footnote")) }
        }
        .listStyle(.insetGrouped)
        .scrollContentBackground(.hidden)
        .background(Theme.background)
        .navigationTitle(L("more.maint"))
        .navigationBarTitleDisplayMode(.inline)
        .disabled(busy)
        .sheet(item: $form) { r in
            MaintenanceFormView(existing: r.existing, others: r.others) { await reload() }
        }
    }

    @ViewBuilder
    private var targetRows: some View {
        let cat = MaintTarget.catalog(state)
        if m.allMonitors == true { Text(L("maint.allMonitors")).font(.body) }
        if m.allServers == true { Text(L("maint.allServers")).font(.body) }
        ForEach(m.monitorIds ?? [], id: \.self) { id in
            MaintTargetRow(t: cat.monitors.first { $0.id == id }
                           ?? MaintTarget(kind: .monitor, id: id, name: L("maint.monitorN", id), type: "", tone: .idle))
        }
        ForEach(m.serverIds ?? [], id: \.self) { id in
            MaintTargetRow(t: cat.servers.first { $0.id == id }
                           ?? MaintTarget(kind: .server, id: id, name: L("maint.serverN", id), type: L("maint.kind.server"), tone: .idle))
        }
    }

    private func actionButton(_ title: String, _ op: @escaping (MaintenanceAPI) async throws -> Void) -> some View {
        Button(title) {
            guard let mapi else { return }
            busy = true; error = nil
            Task {
                do { try await op(mapi); await reload() } catch { self.error = AppState.errorText(error) }
                busy = false
            }
        }
    }

    private func reload() async {
        await onChange()
        if let list = try? await mapi?.maintenances(), let fresh = list.first(where: { $0.id == m.id }) { m = fresh }
        await state.refresh()
    }

    private func confirmDelete() {
        guard let mapi else { return }
        let id = m.id
        state.confirming = ConfirmRequest(title: L("maint.deleteTitle", m.title), detail: L("maint.deleteDetail"),
                                          verb: L("confirm.verb.delete"), destructive: true) { signer in
            try await mapi.deleteMaintenance(id: id, signer: signer)
            await onChange()
            dismiss()
        }
    }
}
