import SwiftUI

/// İzleyici ayrıntısına gezinme değeri (olay kimliği Int ile karışmasın).
struct MonitorRoute: Hashable {
    var id: Int
}

enum MonitorTypeName {
    static func label(_ type: String?) -> String? {
        guard let t = type, !t.isEmpty else { return nil }
        switch t {
        case "http": return "HTTP"
        case "keyword": return L("mtype.keyword")
        case "json": return "JSON"
        case "tcp": return "TCP"
        case "ping": return "Ping"
        case "dns": return "DNS"
        case "push": return "Push"
        case "postgres": return "PostgreSQL"
        case "mysql": return "MySQL"
        case "mssql": return "SQL Server"
        case "redis": return "Redis"
        case "mongodb": return "MongoDB"
        case "mqtt": return "MQTT"
        case "snmp": return "SNMP"
        case "grpc": return "gRPC"
        case "websocket": return "WebSocket"
        case "smtp": return "SMTP"
        case "ssl", "tls": return "TLS"
        default: return t.uppercased()
        }
    }
}

extension HomeMonitor {
    /// Eski panel (home_v2 yok): /api/monitors listesinden satır; çizgi son kontrollerden.
    init(item m: MonitorItem) {
        let pings = m.pings ?? []
        self.init(id: m.id, name: m.name, type: m.type, status: m.status, active: m.active ?? true,
                  inMaintenance: m.inMaintenance ?? false, uptime24h: m.uptime24h,
                  h: pings.map { $0 >= 0 ? $0 : nil }, d: pings.map { $0 == -2 ? 1 : 0 }, lastPing: m.lastPing)
    }
}

/// İzleyiciler sekmesi: liste + ayrıntı gezinmesi; derin bağlantı ve Durum satırı openMonitorId ile açar.
struct MonitorsTab: View {
    @Environment(AppState.self) private var state
    @State private var path = NavigationPath()

    var body: some View {
        NavigationStack(path: $path) {
            MonitorListView()
                .navigationDestination(for: MonitorRoute.self) { MonitorDetailView(monitorId: $0.id) }
                .navigationDestination(for: Int.self) { IncidentDetailView(incidentId: $0) }
        }
        .onChange(of: state.openMonitorId, initial: true) { _, id in
            guard let id else { return }
            var p = NavigationPath()
            p.append(MonitorRoute(id: id))
            path = p
            state.openMonitorId = nil
        }
    }
}

struct MonitorListView: View {
    @Environment(AppState.self) private var state
    @State private var query = ""
    @FocusState private var searchFocused: Bool
    @State private var filter: Filter = .all
    @State private var typeFilter: String?
    @State private var tagFilter: Int?
    @State private var showAdd = false
    @State private var selecting = false
    @State private var selected = Set<Int>()
    @State private var editTarget: EditTarget?
    @State private var actionError: String?

    enum Filter: Hashable { case all, problem, maintenance, paused }

    /// Ana ekran önbelleği (home_v2); yoksa /api/monitors listesi.
    private var rows: [HomeMonitor] {
        if let list = state.home?.monitors { return list }
        return state.monitors.map { HomeMonitor(item: $0) }
    }

    private var meta: [Int: MonitorItem] {
        Dictionary(state.monitors.map { ($0.id, $0) }, uniquingKeysWith: { a, _ in a })
    }

    private static func rank(_ m: HomeMonitor) -> Int {
        switch m.tone {
        case .down: return 0
        case .degraded: return 1
        case .maintenance: return m.isPaused ? 4 : 2
        case .ok: return 3
        case .idle: return 4
        }
    }

    private func matches(_ m: HomeMonitor, _ f: Filter) -> Bool {
        switch f {
        case .all: return true
        case .problem: return !m.isPaused && (m.tone == .down || m.tone == .degraded)
        case .maintenance: return !m.isPaused && m.tone == .maintenance
        case .paused: return m.isPaused
        }
    }

    private var visible: [HomeMonitor] {
        let q = query.trimmingCharacters(in: .whitespaces)
        let info = meta
        var since: [Int: Int] = [:]
        for i in state.incidents where i.isOpen && i.kind == "monitor" {
            if let id = i.monitorId { since[id] = min(since[id] ?? i.startedAt, i.startedAt) }
        }
        return rows.filter { m in
            guard matches(m, filter) else { return false }
            if let t = typeFilter, m.type != t { return false }
            if let tag = tagFilter, !(info[m.id]?.tags ?? []).contains(where: { $0.id == tag }) { return false }
            if q.isEmpty { return true }
            return m.name.localizedCaseInsensitiveContains(q) || (info[m.id]?.target ?? "").localizedCaseInsensitiveContains(q)
        }
        .sorted {
            let a = Self.rank($0), b = Self.rank($1)
            if a != b { return a < b }
            // Kesintidekiler arasında en uzun süren önce (taslak: bekci.app 18 dk, sonra api 4 dk).
            if a == 0, let x = since[$0.id], let y = since[$1.id], x != y { return x < y }
            return $0.name.localizedStandardCompare($1.name) == .orderedAscending
        }
    }

    private var types: [String] { Array(Set(rows.compactMap(\.type))).sorted() }

    private var tags: [MonitorTagRef] {
        var seen = Set<Int>(), out: [MonitorTagRef] = []
        for m in state.monitors { for t in m.tags ?? [] where seen.insert(t.id).inserted { out.append(t) } }
        return out.sorted { $0.name.localizedStandardCompare($1.name) == .orderedAscending }
    }

    private func downFor(_ id: Int) -> String? {
        guard let inc = state.incidents.first(where: { $0.isOpen && $0.monitorId == id && $0.kind == "monitor" }) else { return nil }
        return Fmt.duration(inc.duration(now: state.now))
    }

    var body: some View {
        let list = visible
        ScrollView {
            VStack(alignment: .leading, spacing: 0) {
                header(list)
                searchField
                filterBar
                if list.isEmpty {
                    emptyState
                } else {
                    LazyVStack(spacing: 0) {
                        ForEach(Array(list.enumerated()), id: \.element.id) { i, m in
                            if i > 0 { TKSep(leading: 40) }
                            if selecting {
                                selectRow(m)
                            } else {
                                NavigationLink(value: MonitorRoute(id: m.id)) {
                                    HomeMonitorRow(m: m, typeLabel: nil, downFor: downFor(m.id))
                                        .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .monitorContextMenu(state.canPauseMonitors) { rowMenu(m) }
                            }
                        }
                    }
                    .background(TK.surface, in: RoundedRectangle(cornerRadius: 18, style: .continuous))
                    Text(state.home?.monitors != nil ? L("monitors.lineNote") : L("monitors.lineNoteOld"))
                        .font(.system(size: 13)).foregroundStyle(TK.ink2)
                        .padding(.top, 12)
                }
            }
            .frame(maxWidth: .infinity, alignment: .leading)
            .padding(.horizontal, 20).tkReadable()
            .padding(.top, 4)
            .padding(.bottom, 24)
        }
        .background(TK.bg)
        .refreshable { await state.refresh() }
        .toolbar(.hidden, for: .navigationBar)
        .navigationTitle(L("monitors.title"))
        .safeAreaInset(edge: .bottom) {
            if selecting {
                MonitorBulkBar(selected: selected) {
                    selecting = false
                    selected = []
                }
            }
        }
        .sheet(item: $editTarget) { t in
            MonitorEditView(monitorId: t.id) { _ in Task { await state.refresh() } }
        }
        .alert(L("err.action"), isPresented: Binding(get: { actionError != nil }, set: { if !$0 { actionError = nil } })) {
            Button(L("common.close"), role: .cancel) {}
        } message: { Text(actionError ?? "") }
        .onChange(of: state.canManageMonitors) { _, ok in if !ok { selecting = false; selected = [] } }
        .sheet(isPresented: $showAdd) {
            if state.canManage {
                MonitorEditView(monitorId: nil) { _ in Task { await state.refresh() } }
            } else {
                ManageOffSheet(title: L("monitors.add"), text: L("monitor.manageOff"), actionTitle: L("monitor.manageOpen")) {
                    state.tab = .more
                    state.showAccount = true
                }
            }
        }
    }

    // MARK: Eylemler (535)

    private func selectRow(_ m: HomeMonitor) -> some View {
        let on = selected.contains(m.id)
        return Button {
            if on { selected.remove(m.id) } else { selected.insert(m.id) }
        } label: {
            HStack(spacing: 0) {
                Image(systemName: on ? "checkmark.circle.fill" : "circle")
                    .font(.title3)
                    .foregroundStyle(on ? Theme.ink : Color.secondary)
                    .padding(.leading, 12)
                HomeMonitorRow(m: m, typeLabel: nil, downFor: downFor(m.id))
            }
            .contentShape(Rectangle())
        }
        .buttonStyle(.plain)
        .accessibilityAddTraits(on ? .isSelected : [])
    }

    @ViewBuilder
    private func rowMenu(_ m: HomeMonitor) -> some View {
        MonitorMenuItems(paused: m.isPaused,
                         onPause: {
                             Task { actionError = await state.setMonitorPaused(m.id, paused: !m.isPaused) }
                         },
                         onClone: {
                             Task {
                                 switch await state.cloneMonitor(m.id) {
                                 case .success(let nid): editTarget = EditTarget(id: nid)
                                 case .failure(let e): actionError = e.text
                                 }
                             }
                         },
                         onEdit: { editTarget = EditTarget(id: m.id) },
                         onDelete: {
                             let tagIds = meta[m.id]?.tags?.map(\.id) ?? []
                             Task { await state.askDeleteMonitor(id: m.id, name: m.name, tagIds: tagIds) }
                         })
    }

    // MARK: Başlık ve arama (taslak .lt, .search)

    private func header(_ list: [HomeMonitor]) -> some View {
        TKLargeTitle(text: L("monitors.title")) {
            HStack(spacing: 14) {
                if selecting {
                    let ids = Set(list.map(\.id))
                    Button(selected == ids && !ids.isEmpty ? L("sel.none") : L("sel.all")) {
                        selected = selected == ids ? [] : ids
                    }
                    .font(.system(size: 17)).foregroundStyle(TK.ink2)
                }
                if state.canManageMonitors && !rows.isEmpty {
                    Button(selecting ? L("sel.done") : L("sel.select")) {
                        selecting.toggle()
                        selected = []
                    }
                    .font(.system(size: 17, weight: selecting ? .semibold : .regular))
                    .foregroundStyle(selecting ? Theme.ink : TK.ink2)
                    .frame(minHeight: 44)
                    .accessibilityIdentifier("monitors.select")
                }
                if state.canManage && !selecting {
                    Button { showAdd = true } label: { TKCircleIcon(systemName: "plus") }
                        .buttonStyle(.plain)
                        .frame(minWidth: 44, minHeight: 44)
                        .accessibilityLabel(L("monitors.add"))
                }
            }
        }
    }

    /// Kompakt arama (Fable 11): görünür 36 pt, dokunma alanı 44 pt (alanın tamamı odaklar).
    private var searchField: some View {
        HStack(spacing: 8) {
            Image(systemName: "magnifyingglass").font(.system(size: 15)).foregroundStyle(TK.ink2)
                .accessibilityHidden(true)
            TextField("", text: $query, prompt: Text(L("monitors.searchShort")).foregroundStyle(TK.ink2))
                .font(.system(size: 17))
                .focused($searchFocused)
                .textInputAutocapitalization(.never)
                .autocorrectionDisabled()
                .submitLabel(.search)
            if !query.isEmpty {
                Button { query = "" } label: {
                    Image(systemName: "xmark.circle.fill").foregroundStyle(TK.ink3)
                        .frame(width: 44, height: 44)
                        .contentShape(Rectangle())
                }
                .buttonStyle(.plain)
                .padding(.trailing, -10)
                .accessibilityLabel(L("filter.clear"))
            }
        }
        .padding(.horizontal, 10)
        .frame(height: 36)
        .background(TK.quiet, in: RoundedRectangle(cornerRadius: 11, style: .continuous))
        .frame(minHeight: 44)
        .contentShape(Rectangle())
        .onTapGesture { searchFocused = true }
        .padding(.bottom, 8)
    }

    // MARK: Süzgeç

    private var filterBar: some View {
        let all = rows
        return ScrollView(.horizontal, showsIndicators: false) {
            HStack(spacing: 8) {
                chip(L("filter.all", all.count), filter == .all) { filter = .all }
                chip(L("filter.problem", all.filter { matches($0, .problem) }.count), filter == .problem) { filter = .problem }
                let maint = all.filter { matches($0, .maintenance) }.count
                if maint > 0 || filter == .maintenance {
                    chip(L("filter.maintenance", maint), filter == .maintenance) { filter = .maintenance }
                }
                let paused = all.filter { matches($0, .paused) }.count
                if paused > 0 || filter == .paused {
                    chip(L("filter.paused", paused), filter == .paused) { filter = .paused }
                }
                if types.count > 1 {
                    Menu {
                        Button(L("filter.anyType")) { typeFilter = nil }
                        ForEach(types, id: \.self) { t in
                            Button(MonitorTypeName.label(t) ?? t) { typeFilter = t }
                        }
                    } label: {
                        chipLabel(typeFilter.flatMap { MonitorTypeName.label($0) } ?? L("filter.type"), typeFilter != nil, menu: true)
                    }
                }
                if !tags.isEmpty {
                    Menu {
                        Button(L("filter.anyTag")) { tagFilter = nil }
                        ForEach(tags, id: \.id) { t in
                            Button(t.name) { tagFilter = t.id }
                        }
                    } label: {
                        chipLabel(tags.first { $0.id == tagFilter }?.name ?? L("filter.tag"), tagFilter != nil, menu: true)
                    }
                }
            }
        }
        .scrollClipDisabled()
        .padding(.top, -5)
        .padding(.bottom, 9)
    }

    private func chip(_ text: String, _ on: Bool, _ action: @escaping () -> Void) -> some View {
        Button(action: action) { chipLabel(text, on, menu: false) }
            .buttonStyle(.plain)
            .accessibilityAddTraits(on ? .isSelected : [])
    }

    private func chipLabel(_ text: String, _ on: Bool, menu: Bool) -> some View {
        TKChip(text: text, on: on, menu: menu)
            .frame(minHeight: 44)
    }

    @ViewBuilder
    private var emptyState: some View {
        let searching = !query.isEmpty || filter != .all || typeFilter != nil || tagFilter != nil
        VStack(spacing: 10) {
            Image(systemName: searching ? "magnifyingglass" : "list.bullet")
                .font(.title2).foregroundStyle(.secondary)
            Text(searching ? L("monitors.noMatch") : L("monitors.empty"))
                .font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
            if searching {
                Button(L("filter.clear")) {
                    query = ""; filter = .all; typeFilter = nil; tagFilter = nil
                }
                .buttonStyle(ActionButtonStyle(prominent: false))
            }
        }
        .frame(maxWidth: .infinity)
        .padding(.vertical, 40)
    }
}

/// Bu cihazda yönetim kapalıyken ekleme/düzenleme yerine açılan sayfa: nedeni ve "Bu cihaz" ekranına yol.
struct ManageOffSheet: View {
    @Environment(\.dismiss) private var dismiss
    var title: String
    var text: String
    var actionTitle: String? = nil
    var action: (() -> Void)? = nil

    var body: some View {
        NavigationStack {
            VStack(spacing: 14) {
                Image(systemName: "hammer").font(.title2).foregroundStyle(.secondary)
                Text(text).font(.body).foregroundStyle(.secondary).multilineTextAlignment(.center)
                if let actionTitle, let action {
                    Button(actionTitle) {
                        dismiss()
                        action()
                    }
                    .buttonStyle(ActionButtonStyle(prominent: true))
                }
            }
            .padding(24)
            .frame(maxWidth: .infinity, maxHeight: .infinity)
            .background(Theme.background)
            .navigationTitle(title)
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("common.close")) { dismiss() } }
            }
        }
        .presentationDetents([.medium])
    }
}
