import SwiftUI

/// İzleyici eylemleri (535): duraklat/sürdür, kopyala, bakıma al, sil (Face ID), uzun basınca menü,
/// toplu seçim, kanal ve etiket ataması. İzin yoksa eylem hiç gösterilmez (gri değil).
extension AppState {
    var monitorActions: MonitorActionsAPI? {
        features?.mobileManage == true ? api as? MonitorActionsAPI : nil
    }

    /// Duraklat ve sürdür müdahale düzeyinde de açık.
    var canPauseMonitors: Bool { canAct && monitorActions != nil }
    /// Kopyala, düzenle, sil, toplu, kanal/etiket ataması yönetim düzeyinde.
    var canManageMonitors: Bool { canManage && monitorActions != nil }

    /// Hata iletisi döner; nil başarı.
    func setMonitorPaused(_ id: Int, paused: Bool) async -> String? {
        guard let a = monitorActions else { return L("err.action") }
        do {
            if paused { try await a.pauseMonitor(id: id) } else { try await a.resumeMonitor(id: id) }
        } catch { return Self.errorText(error) }
        await refresh()
        return nil
    }

    func cloneMonitor(_ id: Int) async -> Result<Int, MonitorActionError> {
        guard let a = monitorActions else { return .failure(.init(text: L("err.action"))) }
        do {
            let nid = try await a.cloneMonitor(id: id)
            await refresh()
            return .success(nid)
        } catch { return .failure(.init(text: Self.errorText(error))) }
    }

    func bulkMonitors(_ ids: [Int], action: String, tagId: Int? = nil) async -> String? {
        guard let a = monitorActions, !ids.isEmpty else { return L("err.action") }
        do { try await a.bulkMonitors(ids: ids, action: action, tagId: tagId) } catch { return Self.errorText(error) }
        await refresh()
        return nil
    }

    /// Silme onayını hazırlar (geçmiş şeridi, olay ve sayfa sayısı) ve ConfirmSheet'i açar.
    func askDeleteMonitor(id: Int, name: String, tagIds: [Int], after: @escaping @MainActor () -> Void = {}) async {
        guard let a = monitorActions else { return }
        let sum = await a.deleteSummary(id: id, tagIds: tagIds)
        confirming = ConfirmRequest(title: L("confirm.monitorDelete.title", name),
                                    detail: L("confirm.monitorDelete.detail", sum.incidents, Fmt.countWord(sum.pages)),
                                    verb: L("confirm.verb.delete"), destructive: true, history: sum.days) { [weak self] signer in
            try await a.deleteMonitor(id: id, signer: signer)
            await self?.refresh()
            after()
        }
    }
}

struct MonitorActionError: Error { var text: String }

/// Ayrıntı ve uzun basınca menüsündeki ortak eylem öğeleri.
struct MonitorMenuItems: View {
    @Environment(AppState.self) private var state
    var paused: Bool
    var onPause: () -> Void
    var onClone: (() -> Void)?
    var onEdit: (() -> Void)?
    var onMaintenance: (() -> Void)?
    var onDelete: (() -> Void)?

    var body: some View {
        if state.canPauseMonitors {
            Button(action: onPause) {
                Label(paused ? L("mact.resume") : L("mact.pause"), systemImage: paused ? "play" : "pause")
            }
        }
        if state.canManageMonitors {
            if let onEdit { Button(action: onEdit) { Label(L("monitor.edit"), systemImage: "pencil") } }
            if let onClone { Button(action: onClone) { Label(L("mact.clone"), systemImage: "plus.square.on.square") } }
        }
        if let onMaintenance, state.canAct, state.features?.quickMaintenance == true, state.monitorActions != nil {
            Button(action: onMaintenance) { Label(L("mact.maintenance"), systemImage: "wrench.and.screwdriver") }
        }
        if state.canManageMonitors, let onDelete {
            Divider()
            Button(role: .destructive, action: onDelete) { Label(L("mact.delete"), systemImage: "trash") }
        }
    }
}

/// Ayrıntıdan kanal ya da etiket ataması (PUT /api/monitors/{id}/notifications | tags).
struct MonitorAssignSheet: View {
    enum Kind: String, Identifiable { case channels, tags; var id: String { rawValue } }

    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    var monitorId: Int
    var kind: Kind
    var onSaved: () -> Void = {}

    @State private var channels: [ChannelOption] = []
    @State private var tags: [TagOption] = []
    @State private var selectedChannels = Set<Int>()
    @State private var selectedTags: [MonitorTagRef] = []
    @State private var initialChannels = Set<Int>()
    @State private var initialTags: [MonitorTagRef] = []
    @State private var loaded = false
    @State private var saving = false
    @State private var error: String?

    private var changed: Bool {
        kind == .channels ? selectedChannels != initialChannels : Set(selectedTags.map(\.id)) != Set(initialTags.map(\.id))
    }

    var body: some View {
        NavigationStack {
            Group {
                if !loaded {
                    ProgressView().frame(maxWidth: .infinity, maxHeight: .infinity)
                } else {
                    List {
                        if kind == .channels {
                            Section {
                                ForEach(channels) { c in
                                    Toggle(isOn: Binding(get: { selectedChannels.contains(c.id) },
                                                         set: { if $0 { selectedChannels.insert(c.id) } else { selectedChannels.remove(c.id) } })) {
                                        VStack(alignment: .leading, spacing: 2) {
                                            Text(c.name).lineLimit(2)
                                            if c.active == false {
                                                Text(L("form.channelOff")).font(.footnote).foregroundStyle(.secondary)
                                            }
                                        }
                                    }
                                    .tint(Theme.ink)
                                }
                            } footer: { Text(L("mact.channelsNote")) }
                        } else {
                            ForEach(tags) { t in
                                let on = selectedTags.contains { $0.id == t.id }
                                Button {
                                    if on { selectedTags.removeAll { $0.id == t.id } } else { selectedTags.append(MonitorTagRef(id: t.id, name: t.name, value: nil)) }
                                } label: {
                                    HStack {
                                        Circle().fill(Color(hexString: t.color) ?? Theme.maintenance).frame(width: 10, height: 10)
                                        Text(t.name).foregroundStyle(Theme.ink)
                                        Spacer()
                                        if on { Image(systemName: "checkmark").foregroundStyle(Theme.ink) }
                                    }
                                    .frame(minHeight: 44)
                                    .contentShape(Rectangle())
                                }
                                .buttonStyle(.plain)
                                .accessibilityAddTraits(on ? .isSelected : [])
                            }
                        }
                        if let error {
                            Text(error).font(.footnote).foregroundStyle(Theme.down).listRowBackground(Color.clear)
                        }
                    }
                }
            }
            .background(Theme.background)
            .navigationTitle(kind == .channels ? L("mact.channels") : L("mact.tags"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar {
                ToolbarItem(placement: .cancellationAction) { Button(L("form.cancel")) { dismiss() } }
                ToolbarItem(placement: .confirmationAction) {
                    if saving { ProgressView() } else {
                        Button(L("form.save")) { Task { await save() } }
                            .fontWeight(.semibold)
                            .disabled(!loaded || !changed)
                    }
                }
            }
        }
        .presentationDetents([.medium, .large])
        .task { await load() }
    }

    private func load() async {
        guard let api = state.api as? MonitorFormAPI else { return }
        do {
            let d = try await api.monitorEdit(id: monitorId)
            if kind == .channels {
                channels = try await api.channelOptions()
                selectedChannels = Set(d.notificationIds)
                initialChannels = selectedChannels
            } else {
                tags = try await api.tagOptions()
                selectedTags = d.tags
                initialTags = d.tags
            }
            loaded = true
        } catch {
            self.error = AppState.errorText(error)
            loaded = true
        }
    }

    private func save() async {
        saving = true
        defer { saving = false }
        do {
            if kind == .channels {
                guard let a = state.monitorActions else { return }
                try await a.setMonitorChannels(id: monitorId, ids: selectedChannels.sorted())
            } else {
                guard let api = state.api as? MonitorFormAPI else { return }
                // Var olan değerli etiketler korunur.
                let keep = initialTags.filter { t in selectedTags.contains { $0.id == t.id } }
                let added = selectedTags.filter { t in !initialTags.contains { $0.id == t.id } }
                try await api.setMonitorTags(id: monitorId, tags: keep + added)
            }
            await state.refresh()
            onSaved()
            dismiss()
        } catch {
            self.error = AppState.errorText(error)
        }
    }
}

/// Seç kipinin alt çubuğu: seçili sayısı, Duraklat, Sürdür, Etiket ekle.
struct MonitorBulkBar: View {
    @Environment(AppState.self) private var state
    var selected: Set<Int>
    var onDone: () -> Void

    @State private var tags: [TagOption] = []
    @State private var busy = false
    @State private var error: String?

    var body: some View {
        VStack(spacing: 8) {
            if let error { Text(error).font(.footnote).foregroundStyle(Theme.down) }
            HStack {
                Text(selected.isEmpty ? L("sel.hint") : L("sel.count", selected.count))
                    .font(.subheadline.weight(.semibold)).foregroundStyle(Theme.ink)
                Spacer()
                if busy { ProgressView() }
            }
            HStack(spacing: 8) {
                Button(L("mact.pause")) { run("pause") }
                    .buttonStyle(ActionButtonStyle(prominent: false))
                Button(L("mact.resume")) { run("resume") }
                    .buttonStyle(ActionButtonStyle(prominent: false))
                if !tags.isEmpty {
                    Menu {
                        ForEach(tags) { t in Button(t.name) { run("add_tag", tag: t.id) } }
                    } label: {
                        Text(L("sel.addTag"))
                            .font(.body.weight(.semibold))
                            .foregroundStyle(Theme.inkOnFill)
                            .lineLimit(1).minimumScaleFactor(0.8)
                            .frame(maxWidth: .infinity, minHeight: 50)
                            .background(Theme.ink, in: RoundedRectangle(cornerRadius: 14, style: .continuous))
                    }
                    .opacity(selected.isEmpty || busy ? 0.4 : 1)
                }
            }
            .disabled(selected.isEmpty || busy)
        }
        .padding(.horizontal, 16)
        .padding(.vertical, 10)
        .background(.bar)
        .task {
            if let api = state.api as? MonitorFormAPI { tags = (try? await api.tagOptions()) ?? [] }
        }
    }

    private func run(_ action: String, tag: Int? = nil) {
        busy = true
        error = nil
        Task {
            let err = await state.bulkMonitors(selected.sorted(), action: action, tagId: tag)
            busy = false
            if let err { error = err } else { onDone() }
        }
    }
}

/// Tek izleyici için hızlı bakım (izleyici seçili gelir).
struct MonitorMaintenanceSheet: View {
    @Environment(AppState.self) private var state
    @Environment(\.dismiss) private var dismiss
    var monitorId: Int
    var name: String
    @State private var minutes = 60
    @State private var busy = false
    @State private var error: String?
    private let options = [30, 60, 120, 240]

    var body: some View {
        NavigationStack {
            VStack(alignment: .leading, spacing: 20) {
                Text(L("mact.maintHint", name)).font(.body).foregroundStyle(.secondary)
                VStack(spacing: 10) {
                    ForEach(options, id: \.self) { m in
                        Button { minutes = m } label: {
                            HStack {
                                Text(Fmt.duration(m * 60)).font(.body)
                                Spacer()
                                if minutes == m { Image(systemName: "checkmark") }
                            }
                            .padding(.horizontal, 16).frame(minHeight: 50)
                            .background(Theme.surface, in: RoundedRectangle(cornerRadius: 12, style: .continuous))
                        }
                        .buttonStyle(.plain)
                        .accessibilityAddTraits(minutes == m ? .isSelected : [])
                    }
                }
                if let error { Text(error).font(.subheadline).foregroundStyle(Theme.down) }
                Spacer()
                Button {
                    busy = true
                    Task {
                        do {
                            try await state.monitorActions?.monitorMaintenance(ids: [monitorId], minutes: minutes, title: L("maint.title"))
                            await state.refresh()
                            dismiss()
                        } catch { self.error = AppState.errorText(error) }
                        busy = false
                    }
                } label: {
                    if busy { ProgressView() } else { Text(L("maint.confirm")) }
                }
                .buttonStyle(ActionButtonStyle(prominent: true))
                .disabled(busy)
            }
            .padding(20)
            .background(Theme.background)
            .navigationTitle(L("mact.maintenance"))
            .navigationBarTitleDisplayMode(.inline)
            .toolbar { ToolbarItem(placement: .cancellationAction) { Button(L("common.cancel")) { dismiss() } } }
        }
        .presentationDetents([.medium, .large])
    }
}

/// Düzenleme alt sayfasının hedefi (yeni kopya ya da var olan izleyici).
struct EditTarget: Identifiable, Hashable { var id: Int }

enum MonitorEditAction: Equatable { case pause, resume, clone, delete }

struct MonitorEditFooter {
    var paused: Bool
    var handle: (MonitorEditAction) -> Void
}

extension View {
    /// İzin yoksa uzun basınca menü hiç bağlanmaz (boş menü kalkışı da olmaz).
    @ViewBuilder
    func monitorContextMenu<M: View>(_ enabled: Bool, @ViewBuilder _ items: () -> M) -> some View {
        if enabled { contextMenu(menuItems: items) } else { self }
    }
}
